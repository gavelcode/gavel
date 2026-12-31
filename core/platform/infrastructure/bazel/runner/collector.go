package runner

import (
	"encoding/json"
)

type SARIFReport struct {
	Data   []byte
	Source string
	Labels []string
}

func ExtractToolName(data []byte, filename string) string {
	var doc struct {
		Runs []struct {
			Tool struct {
				Driver struct {
					Name string `json:"name"`
				} `json:"driver"`
			} `json:"tool"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(data, &doc); err == nil && len(doc.Runs) > 0 {
		name := doc.Runs[0].Tool.Driver.Name
		if name != "" {
			return name
		}
	}
	return filename
}
