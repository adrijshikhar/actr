package engine

import "github.com/adrijshikhar/actr/internal/protocol"

// MaskedRunnerJobLabel uses the same known credentials as the job log before the coordinator starts.
func MaskedRunnerJobLabel(job *protocol.JobSpecification, token string) (string, string) {
	meta := extractJobMetadata(job, "", "")
	parsed, _ := parseContextData(job.ContextData).(map[string]any)
	masker := buildJobMasker(job, token, job.Environment, parsed)
	masker.AddMask(job.Variables["ACTIONS_RUNTIME_TOKEN"])
	masker.AddMask(job.Variables["system.accessToken"])
	masker.AddMask(job.Environment["GITHUB_TOKEN"])
	if github, ok := parsed["github"].(map[string]any); ok {
		if githubToken, ok := github["token"].(string); ok {
			masker.AddMask(githubToken)
		}
	}
	for _, endpoint := range job.Endpoints {
		masker.AddMask(endpoint.URL)
		if endpoint.Authorization != nil {
			for _, value := range endpoint.Authorization.Parameters {
				masker.AddMask(value)
			}
		}
	}
	return masker.Mask(meta.jobID), masker.Mask(meta.jobDisplayName)
}
