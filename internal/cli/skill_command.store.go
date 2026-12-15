package cli

import (
	"encoding/json"
	"os"

	"harness-sync/internal/securefs"
	"harness-sync/internal/syncer"
)

type skillRegistrationFile = syncer.BundleRegistry
type skillRegistration = syncer.BundleRegistration

func loadSkillRegistrations(dir string) (skillRegistrationFile, error) {
	return syncer.ReadBundleRegistry(dir)
}

func saveSkillRegistrations(dir string, entries skillRegistrationFile) error {
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	root, err := securefs.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := root.OpenFile("skill-registrations.json.tmp", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		root.Remove("skill-registrations.json.tmp")
		return err
	}
	if closeErr != nil {
		root.Remove("skill-registrations.json.tmp")
		return closeErr
	}
	if err := root.Rename("skill-registrations.json.tmp", "skill-registrations.json"); err != nil {
		root.Remove("skill-registrations.json.tmp")
		return err
	}
	return nil
}
