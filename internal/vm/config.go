package vm

import "fmt"

var allowedConfigKeys = map[string]struct{}{
	"cpu_cores":      {},
	"ram":            {},
	"disk_size":      {},
	"display":        {},
	"guest_os":       {},
	"secureboot":     {},
	"tpm":            {},
	"iso":            {},
	"network":        {},
	"public_dir":     {},
	"ryovm_os":       {},
	"ryovm_ssh_user": {},
	"ryovm_burn":     {},
}

// SetConfig changes one allowed scalar key. quickemu reads the file only at
// launch, so a running machine takes the change at its next start. The disk
// size is the exception: writing it changes nothing about the disk, so it
// needs Resize once there is one.
func (m *Manager) SetConfig(name, key, value string) error {
	conf, confPath, err := m.readConf(name)
	if err != nil {
		return err
	}
	if _, ok := allowedConfigKeys[key]; !ok {
		return fmt.Errorf("config key not allowed: %s", key)
	}
	if key == "disk_size" {
		disk, err := m.resolveDisk(name, conf)
		if err != nil {
			return err
		}
		if pathExists(disk) {
			return fmt.Errorf("%s already has a disk; resize it instead", name)
		}
	}
	if value == "" || value == "auto" {
		conf.Delete(key)
	} else if err := conf.Set(key, value); err != nil {
		return err
	}
	return conf.Write(confPath)
}
