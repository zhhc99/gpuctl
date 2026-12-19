package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/zhhc99/gpuctl/internal/locale"
	"gopkg.in/yaml.v3"
)

// Decode only the selected profile and the GPUs it targets.
type Profiles map[string]yaml.Node
type Profile map[string]yaml.Node

type DeviceSettings struct {
	Values     map[string]*int // missing resets, null keeps the current value
	FanControl *bool
	curve      yaml.Node
}

func Load(path string) (Profiles, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New(locale.T("err.no_config"))
	}
	if err != nil {
		return nil, err
	}
	var profiles Profiles
	if err := yaml.Unmarshal(data, &profiles); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if len(profiles) == 0 {
		return nil, errors.New(locale.T("err.no_profiles"))
	}
	return profiles, nil
}

func (profiles Profiles) Lookup(name string) (Profile, error) {
	if name == "" || strings.TrimSpace(name) != name || strings.HasPrefix(name, "-") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return nil, fmt.Errorf(locale.T("err.profile_name"), name)
	}
	node, ok := profiles[name]
	if !ok {
		return nil, fmt.Errorf(locale.T("err.no_profile"), name)
	}
	var profile Profile
	if err := node.Decode(&profile); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(profile) == 0 {
		return nil, fmt.Errorf(locale.T("err.no_match"), name)
	}
	return profile, nil
}

// Keep valid assignments even when another field cannot be decoded.
func DecodeDevice(node yaml.Node) (DeviceSettings, error) {
	var fields map[string]yaml.Node
	if err := node.Decode(&fields); err != nil {
		return DeviceSettings{}, err
	}
	if fields == nil {
		return DeviceSettings{}, errors.New(locale.T("err.empty_device"))
	}
	d := DeviceSettings{Values: make(map[string]*int)}
	var errs []error
	for key, value := range fields {
		switch key {
		case "power_limit", "clock_offset_gpu", "clock_offset_mem", "clock_limit_gpu":
			var v *int
			if err := value.Decode(&v); err != nil || value.ShortTag() == "!!float" {
				errs = append(errs, fmt.Errorf(locale.T("err.invalid_param_val"), key, value.Value))
				continue
			}
			d.Values[key] = v
		case "fan_control":
			var control *bool
			if err := value.Decode(&control); err != nil {
				errs = append(errs, fmt.Errorf("fan_control: %w", err))
				continue
			}
			d.FanControl = control
		case "fan_curve":
			d.curve = value
		default:
			errs = append(errs, fmt.Errorf(locale.T("err.unknown_param"), key))
		}
	}
	if _, present := fields["fan_control"]; !present && len(errs) == 0 {
		d.FanControl = new(bool)
	}
	return d, errors.Join(errs...)
}

// Decode the curve only when enabled. A missing speed must not become 0%.
func (d DeviceSettings) FanCurve() ([]FanCurvePoint, error) {
	var points []map[string]any
	if err := d.curve.Decode(&points); err != nil {
		return nil, err
	}
	curve := make([]FanCurvePoint, len(points))
	for i, point := range points {
		temp, hasTemp := point["temp"].(int)
		fan, hasFan := point["fan"].(int)
		if !hasTemp || !hasFan || len(point) != 2 {
			return nil, fmt.Errorf("point %d: expected integer temp and fan", i)
		}
		curve[i] = FanCurvePoint{Temp: temp, Fan: fan}
	}
	return curve, ValidateFanCurve(curve)
}

func activePath(path string) string {
	return filepath.Join(filepath.Dir(path), "active-profile")
}

func Active(path string) (string, error) {
	data, err := os.ReadFile(activePath(path))
	if errors.Is(err, os.ErrNotExist) {
		return "default", nil
	}
	return strings.TrimSpace(string(data)), err
}

// SaveActive replaces only the selection, preserving comments and formatting in profiles.yaml.
func SaveActive(path, name string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".active-profile-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(name + "\n")
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), activePath(path))
}
