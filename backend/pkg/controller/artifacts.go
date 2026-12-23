package controller

import "defendit/pkg/docker"

// FileSaver copies the new and changed files of a flow's sandbox into its storage, in the background.
type FileSaver interface {
	SaveLater(flowID int64, taskID, subtaskID *int64)
}

// fileSaverOf finds the saver in the Docker client the server was built with; it is nil for a plain one.
func fileSaverOf(dockerClient docker.DockerClient) FileSaver {
	saver, _ := dockerClient.(FileSaver)
	return saver
}

func (fc *FlowContext) saveFiles(taskID, subtaskID *int64) {
	if fc != nil && fc.Files != nil {
		fc.Files.SaveLater(fc.FlowID, taskID, subtaskID)
	}
}
