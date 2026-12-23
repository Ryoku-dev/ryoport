package docker

import (
	"slices"
	"testing"
)

func TestRunSpec(t *testing.T) {
	t.Setenv("HOME", "/home/sam")
	spec := RunSpec{
		Image: "ghcr.io/owner/app:1.2", Name: NameFor("ghcr.io/owner/app:1.2"), Keep: true,
		Ports: SplitList("8080:80, 127.0.0.1:53:53/udp"), Folders: SplitList("~/media:/media data:/var/lib/app:ro"),
		Env: SplitEnv("TZ=Asia/Tokyo, HOSTS=a,b, GREETING=hello there"),
	}
	if err := spec.Check(); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"run", "-d", "--name", "app", "--restart", "unless-stopped", "-p", "8080:80", "-p", "127.0.0.1:53:53/udp",
		"-v", "/home/sam/media:/media", "-v", "data:/var/lib/app:ro", "-e", "TZ=Asia/Tokyo", "-e", "HOSTS=a,b", "-e", "GREETING=hello there",
		"ghcr.io/owner/app:1.2",
	}
	if got := spec.Args(); !slices.Equal(got, want) {
		t.Fatalf("args = %q", got)
	}
}

func TestRunSpecRefusesWhatIsNoValue(t *testing.T) {
	for _, spec := range []RunSpec{
		{}, {Image: "--privileged"}, {Image: "nginx; rm"}, {Image: "nginx", Name: "-x"}, {Image: "nginx", Ports: []string{"web"}},
		{Image: "nginx", Ports: []string{"--privileged"}}, {Image: "nginx", Folders: []string{"/srv"}}, {Image: "nginx", Folders: []string{"--x:/y"}}, {Image: "nginx", Env: []string{"-x"}},
	} {
		if spec.Check() == nil {
			t.Errorf("%+v is accepted", spec)
		}
	}
}
