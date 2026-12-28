package worker

import (
	"context"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/antonybholmes/go-jobs"
	"github.com/antonybholmes/go-sys/env"
	"github.com/rs/zerolog/log"
)

const (
	TestPythonScript = "./scripts/jobs/test.py"
)

func ProcessFile(ctx context.Context,
	job *jobs.Job,
	inputFiles []*jobs.JobFile,
	workDir string,
	inputPaths []string) ([]string, error) {
	// process the downloaded local file

	// simulate time wait 1 minute
	time.Sleep(time.Minute)

	localPath := inputPaths[0]

	env.Info().Str("jobId", job.ID.String()).Str("localPath", inputPaths[0]).Msg("Processing local file")

	outputPath := filepath.Join(workDir, "test.txt")

	// Run the shell command
	cmd := exec.Command("python", TestPythonScript, "--file="+localPath, "--out="+outputPath)
	err := cmd.Run()
	if err != nil {
		log.Error().Str("jobId", job.ID.String()).Err(err).Msg("Failed to run shell command")
		return nil, err
	}

	outputFiles := []string{outputPath}

	return outputFiles, nil
}
