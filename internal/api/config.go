package api

import (
	"io"
	"net/http"
	"os"

	"github.com/Qedr1/rtc2rec/internal/app"
	"go.yaml.in/yaml/v3"
)

func configHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Context().Value(adminKey{}) != true {
		http.Error(w, "Admin login required", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if app.ConfigPath == "" {
		http.Error(w, "", http.StatusGone)
		return
	}

	switch r.Method {
	case "GET":
		data, err := os.ReadFile(app.ConfigPath)
		if err != nil {
			http.Error(w, "", http.StatusNotFound)
			return
		}
		// https://www.ietf.org/archive/id/draft-ietf-httpapi-yaml-mediatypes-00.html
		Response(w, data, "application/yaml")

	case "POST", "PATCH":
		data, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		code := http.StatusInternalServerError
		err = app.UpdateConfig(func(prev []byte) ([]byte, error) {
			if r.Method == "PATCH" {
				merged, err := mergeYAML(prev, data)
				if err != nil {
					code = http.StatusBadRequest
				}
				return merged, err
			}
			if err := yaml.Unmarshal(data, map[string]any{}); err != nil {
				return nil, err
			}
			return data, nil
		})
		if err != nil {
			http.Error(w, err.Error(), code)
		}
	}
}

func mergeYAML(yaml1, yaml2 []byte) ([]byte, error) {
	var config1 map[string]any
	if err := yaml.Unmarshal(yaml1, &config1); err != nil {
		return nil, err
	}

	// Unmarshal the second YAML document into a map
	var config2 map[string]any
	if err := yaml.Unmarshal(yaml2, &config2); err != nil {
		return nil, err
	}

	// Merge the two maps
	if config1 == nil {
		config1 = make(map[string]any)
	}
	config1 = merge(config1, config2)

	// Marshal the merged map into YAML
	return yaml.Marshal(&config1)
}

func merge(dst, src map[string]any) map[string]any {
	for k, v := range src {
		if vv, ok := dst[k]; ok {
			switch vv := vv.(type) {
			case map[string]any:
				v := v.(map[string]any)
				dst[k] = merge(vv, v)
			case []any:
				v := v.([]any)
				dst[k] = v
			default:
				dst[k] = v
			}
		} else {
			dst[k] = v
		}
	}
	return dst
}
