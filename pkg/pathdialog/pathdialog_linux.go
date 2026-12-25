package pathdialog

import "os/exec"

func runLinuxCommand(executable string, args []string) (string, int, error) {
	command := exec.Command(executable, args...)
	stdout, err := command.Output()
	code := -1
	if command.ProcessState != nil {
		code = command.ProcessState.ExitCode()
	}
	return string(stdout), code, err
}

func show(request Request) (Result, error) {
	return showLinuxDialog(request, exec.LookPath, runLinuxCommand)
}

func tell(title, text string) error {
	return showLinuxTell(title, text, exec.LookPath, runLinuxCommand)
}
