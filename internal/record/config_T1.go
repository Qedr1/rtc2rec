package record

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/AlexxIT/go2rtc/internal/app"
	"github.com/AlexxIT/go2rtc/pkg/yaml"
	yamlv3 "go.yaml.in/yaml/v3"
)

type Intervals struct {
	Segment string `yaml:"segment,omitempty" json:"segment"`
	Pre     string `yaml:"prebuffer,omitempty" json:"prebuffer"`
	Post    string `yaml:"postbuffer,omitempty" json:"postbuffer"`
}

// Both numeric and expression inputs are kept as text for round trips.
type retentionHours string

func (h *retentionHours) UnmarshalJSON(data []byte) error {
	if data[0] == '"' {
		return json.Unmarshal(data, (*string)(h))
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil || number == "" {
		return errors.New("retention must be hours or an expression")
	}
	*h = retentionHours(number)
	return nil
}

type Defaults struct {
	Retention retentionHours `yaml:"retention" json:"retention"`
	Root      string         `yaml:"root" json:"root"`
	Intervals `yaml:",inline"`
}
type Camera struct {
	Mode      string `yaml:"mode,omitempty" json:"mode"`
	ONVIF     string `yaml:"onvif,omitempty" json:"onvif"`
	Intervals `yaml:",inline"`
}
type config struct {
	Defaults `yaml:",inline"`
	Streams  map[string]Camera `yaml:"streams"`
}

// Only an absent setting inherits the default. A malformed YAML value must
// never silently enable deletion, even when the loader keeps partial data.
func (c *config) UnmarshalYAML(n *yamlv3.Node) error {
	type plain config
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == "retention" {
			c.Retention = ""
		}
	}
	return n.Decode((*plain)(c))
}

func (d Defaults) effective(c Camera) Defaults {
	// Retention belongs to the archive, not to an individual capture worker.
	d.Retention = ""
	if c.Segment != "" {
		d.Segment = c.Segment
	}
	if c.Pre != "" {
		d.Pre = c.Pre
	}
	if c.Post != "" {
		d.Post = c.Post
	}
	return d
}

func (d Defaults) validate() error {
	if d.Root != "" && (!filepath.IsAbs(d.Root) || strings.ContainsRune(d.Root, 0)) {
		return errors.New("archive root must be an absolute path")
	}
	for key, s := range map[string]string{"segment": d.Segment, "prebuffer": d.Pre, "postbuffer": d.Post} {
		dur, err := time.ParseDuration(s)
		if err != nil || dur < 0 || (dur < time.Second && key != "prebuffer") {
			return fmt.Errorf("invalid %s duration", key)
		}
	}
	return nil
}

func validateName(name string) error {
	if !filepath.IsLocal(name) || name == "." || name != filepath.Base(name) || strings.ContainsAny(name, "/\\\x00") {
		return errors.New("unsafe stream name")
	}
	return nil
}

func (c Camera) validate(name string, d Defaults) error {
	if err := validateName(name); err != nil {
		return err
	}
	switch c.Mode {
	case "off":
	case "motion", "full":
		if d.Root == "" {
			return errors.New("set archive root in Record settings first")
		}
	default:
		return errors.New("mode must be off, full or motion")
	}
	if c.ONVIF != "" {
		if _, err := parseONVIF(c.ONVIF); err != nil {
			return err
		}
	}
	return d.effective(c).validate()
}

func parseONVIF(address string) (*url.URL, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "onvif" || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid ONVIF address")
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return nil, errors.New("invalid ONVIF port")
		}
	}
	return u, nil
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("invalid recording settings")
	}
	return nil
}

func (c Camera) public(sources []string) Camera {
	u, _, err := onvifDevice(sources, c.ONVIF)
	c.ONVIF = ""
	if err == nil {
		u.User = nil
		c.ONVIF = u.String()
	}
	return c
}

// Apply a camera patch to its raw YAML values too, so saving a mode never
// replaces credential references with their expanded runtime values.
type patch struct {
	Mode     *string `json:"mode"`
	Segment  *string `json:"segment"`
	Pre      *string `json:"prebuffer"`
	Post     *string `json:"postbuffer"`
	Address  *string `json:"onvif"`
	User     *string `json:"username"`
	Password *string `json:"password"`
}

func (p patch) apply(c Camera) (Camera, error) {
	if p.Mode != nil {
		c.Mode = *p.Mode
	}
	if p.Segment != nil {
		c.Segment = *p.Segment
	}
	if p.Pre != nil {
		c.Pre = *p.Pre
	}
	if p.Post != nil {
		c.Post = *p.Post
	}
	if p.Address != nil {
		c.ONVIF = *p.Address
	}
	if p.User != nil || p.Password != nil {
		if p.User == nil || p.Password == nil {
			return c, errors.New("provide both username and password")
		}
		if *p.User == "" && c.ONVIF == "" {
			return c, nil
		}
		u, err := url.Parse(c.ONVIF)
		if err != nil || u.Host == "" {
			return c, errors.New("configure ONVIF address first")
		}
		if *p.User == "" {
			u.User = nil
		} else {
			u.User = url.UserPassword(*p.User, *p.Password)
		}
		c.ONVIF = u.String()
	}
	return c, nil
}

func persist(name string, d Defaults, p patch) error {
	return app.UpdateConfig(func(b []byte) ([]byte, error) {
		if name == "" {
			var err error
			for _, item := range []struct{ k, v string }{{"root", d.Root}, {"retention", string(d.Retention)}, {"segment", d.Segment}, {"prebuffer", d.Pre}, {"postbuffer", d.Post}} {
				b, err = yaml.Patch(b, []string{"record", item.k}, item.v)
				if err != nil {
					return nil, err
				}
			}
			return b, nil
		}
		var raw struct {
			Record config `yaml:"record"`
		}
		if err := yaml.Unmarshal(b, &raw); err != nil {
			return nil, err
		}
		entries := raw.Record.Streams
		if entries == nil {
			entries = make(map[string]Camera)
		}
		next, err := p.apply(entries[name])
		if err != nil {
			return nil, err
		}
		entries[name] = next
		return yaml.Patch(b, []string{"record", "streams"}, entries)
	})
}
