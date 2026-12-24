package launch

import "os/exec"

// OpenFolder shows dir in the file manager of the system goos.
func OpenFolder(goos, dir string) error {
	name := "xdg-open"
	switch goos {
	case "windows":
		name = "explorer"
	case "darwin":
		name = "open"
	}
	// No HideConsole: it would hide the file manager's own window.
	cmd := exec.Command(name, dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	// explorer ends with an error status when it did open the folder.
	go func() { _ = cmd.Wait() }()
	return nil
}
