package docker

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Image is one image on disk. Users is how many containers were made from it.
type Image struct {
	ID      string    `json:"id"`
	Tags    []string  `json:"tags"`
	Size    int64     `json:"size"`
	Shared  int64     `json:"shared"`
	Created time.Time `json:"created"`
	Users   int       `json:"users"`
}

// Label is the image's first tag, or its short id once every tag moved on.
func (i Image) Label() string {
	if len(i.Tags) > 0 {
		return i.Tags[0]
	}
	id := strings.TrimPrefix(i.ID, "sha256:")
	return "untagged " + id[:min(12, len(id))]
}

// Volume is one named or anonymous volume. Size is -1 when the engine did
// not measure it.
type Volume struct {
	Name       string    `json:"name"`
	Driver     string    `json:"driver"`
	Mountpoint string    `json:"mountpoint"`
	Project    string    `json:"project,omitempty"`
	Created    time.Time `json:"created"`
	Size       int64     `json:"size"`
	Users      int       `json:"users"`
}

// EngineNetwork is one network the engine keeps. The three it makes itself
// (bridge, host, none) cannot be removed.
type EngineNetwork struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Driver   string `json:"driver"`
	Subnet   string `json:"subnet,omitempty"`
	Internal bool   `json:"internal"`
	Project  string `json:"project,omitempty"`
}

// BuiltIn reports a network the engine makes and keeps itself.
func (n EngineNetwork) BuiltIn() bool {
	return n.Name == "bridge" || n.Name == "host" || n.Name == "none" || n.Name == "podman"
}

// Storage is what the engine keeps on disk besides containers.
type Storage struct {
	Images     []Image
	Volumes    []Volume
	Networks   []EngineNetwork
	BuildCache int64
}

// Unused adds up what no container needs: the parts only unused images hold,
// and the build cache.
func (s Storage) Unused() (images int, bytes int64) {
	for _, image := range s.Images {
		if image.Users == 0 {
			images++
			bytes += max(0, image.Size-max(0, image.Shared))
		}
	}
	return images, bytes + s.BuildCache
}

// Storage reads images, volumes and networks. Measuring volumes walks them,
// so this can take a while on a large engine.
func (c *Client) Storage(ctx context.Context) (Storage, error) {
	var usage struct {
		Images []struct {
			ID         string `json:"Id"`
			RepoTags   []string
			Size       int64
			SharedSize int64
			Created    int64
			Containers int
		}
		Volumes []struct {
			Name, Driver, Mountpoint, CreatedAt string
			Labels                              map[string]string
			UsageData                           *struct {
				Size     int64
				RefCount int
			}
		}
		BuildCache []struct {
			Size   int64
			InUse  bool
			Shared bool
		}
	}
	if err := c.call(ctx, http.MethodGet, "/system/df", nil, storageTimeout, &usage); err != nil {
		return Storage{}, err
	}
	var networks []struct {
		ID           string `json:"Id"`
		Name, Driver string
		Internal     bool
		Labels       map[string]string
		IPAM         struct{ Config []struct{ Subnet string } }
	}
	if err := c.getJSON(ctx, "/networks", nil, &networks); err != nil {
		return Storage{}, err
	}
	var out Storage
	for _, raw := range usage.Images {
		image := Image{ID: raw.ID, Size: raw.Size, Shared: raw.SharedSize, Created: time.Unix(raw.Created, 0), Users: max(0, raw.Containers)}
		for _, tag := range raw.RepoTags {
			if tag != "<none>:<none>" {
				image.Tags = append(image.Tags, tag)
			}
		}
		out.Images = append(out.Images, image)
	}
	for _, raw := range usage.Volumes {
		volume := Volume{Name: raw.Name, Driver: raw.Driver, Mountpoint: raw.Mountpoint, Created: engineTime(raw.CreatedAt), Size: -1, Project: raw.Labels["com.docker.compose.project"]}
		if raw.UsageData != nil {
			volume.Size, volume.Users = raw.UsageData.Size, max(0, raw.UsageData.RefCount)
		}
		out.Volumes = append(out.Volumes, volume)
	}
	for _, item := range usage.BuildCache {
		if !item.InUse && !item.Shared {
			out.BuildCache += item.Size
		}
	}
	for _, raw := range networks {
		network := EngineNetwork{ID: raw.ID, Name: raw.Name, Driver: raw.Driver, Internal: raw.Internal, Project: raw.Labels["com.docker.compose.project"]}
		if len(raw.IPAM.Config) > 0 {
			network.Subnet = raw.IPAM.Config[0].Subnet
		}
		out.Networks = append(out.Networks, network)
	}
	sort.Slice(out.Images, func(i, j int) bool { return out.Images[i].Label() < out.Images[j].Label() })
	sort.Slice(out.Volumes, func(i, j int) bool { return out.Volumes[i].Name < out.Volumes[j].Name })
	sort.Slice(out.Networks, func(i, j int) bool { return out.Networks[i].Name < out.Networks[j].Name })
	return out, nil
}

const storageTimeout = 2 * time.Minute

// RemoveImage deletes an image by id. allTags is needed once it carries
// several; without it the engine also refuses an image a stopped container
// still uses, which is the answer the caller wants.
func (c *Client) RemoveImage(ctx context.Context, id string, allTags bool) error {
	query := url.Values{}
	if allTags {
		query.Set("force", "1")
	}
	return c.call(ctx, http.MethodDelete, "/images/"+url.PathEscape(id), query, storageTimeout, nil)
}

func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	return c.call(ctx, http.MethodDelete, "/volumes/"+url.PathEscape(name), nil, actionTimeout, nil)
}

func (c *Client) RemoveNetwork(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, "/networks/"+url.PathEscape(id), nil, actionTimeout, nil)
}

// PruneImages deletes every image no container uses and the build cache, and
// returns the bytes that came back. Containers and volumes stay.
func (c *Client) PruneImages(ctx context.Context) (int64, error) {
	var images, cache struct{ SpaceReclaimed int64 }
	if err := c.call(ctx, http.MethodPost, "/images/prune", url.Values{"filters": {`{"dangling":["false"]}`}}, storageTimeout, &images); err != nil {
		return 0, err
	}
	// Podman has no build cache endpoint; the images are what counts.
	_ = c.call(ctx, http.MethodPost, "/build/prune", nil, storageTimeout, &cache)
	return images.SpaceReclaimed + cache.SpaceReclaimed, nil
}
