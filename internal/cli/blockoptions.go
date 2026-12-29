package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/mad01/box/internal/source"
)

// blockOptions holds the options a block takes, by name.
type blockOptions map[string]blockOption

// blockOption is one option of a block.
type blockOption struct {
	schema optionSchema
	// set takes the value a caller sent, or says what is wrong with it.
	set func(value json.RawMessage) error
}

// optionSchema is the JSON schema of one option.
type optionSchema struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	Default     any    `json:"default,omitempty"`
	// Items is the schema of each item of an array, and Members that of each
	// member of an object.
	Items   *itemSchema `json:"items,omitempty"`
	Members *itemSchema `json:"additionalProperties,omitempty"`
}

// itemSchema is the JSON schema of a value inside an option.
type itemSchema struct {
	Type string `json:"type"`
}

// schema returns the JSON schema of the options.
func (o blockOptions) schema() (json.RawMessage, error) {
	properties := map[string]optionSchema{}
	for name, option := range o {
		properties[name] = option.schema
	}
	return json.Marshal(map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	})
}

// set sets the options to given, a JSON object with a member for each one to
// set, or nil for none. It is the only check there is, because Rex passes on
// whatever a caller sends. The error names every option that is wrong, and
// then some may be set.
func (o blockOptions) set(given json.RawMessage) error {
	if given == nil {
		return nil
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(given, &values); err != nil {
		return errors.New("options: want an object")
	}
	names := slices.Sorted(maps.Keys(o))
	var wrong, unknown []string
	for _, name := range slices.Sorted(maps.Keys(values)) {
		option, ok := o[name]
		if !ok {
			unknown = append(unknown,
				fmt.Sprintf("no option %q, want one of %s", name, strings.Join(names, ", ")))
			continue
		}
		if err := option.set(values[name]); err != nil {
			wrong = append(wrong, fmt.Sprintf("%s: %v", name, err))
		}
	}
	if wrong = append(wrong, unknown...); len(wrong) > 0 {
		return errors.New("options: " + strings.Join(wrong, "; "))
	}
	return nil
}

// flagOptions returns flags as options. An option is a flag under another
// spelling: --card-style is card_style. A flag that is on or off takes a JSON
// boolean, one that counts an integer, and any other a string. The flag
// itself checks the value.
func flagOptions(flags *pflag.FlagSet) blockOptions {
	options := blockOptions{}
	flags.VisitAll(func(f *pflag.Flag) {
		_, usage := pflag.UnquoteUsage(f)
		kind, byDefault := flagType(f)
		options[strings.ReplaceAll(f.Name, "-", "_")] = blockOption{
			schema: optionSchema{Type: kind, Description: usage, Default: byDefault},
			set:    func(value json.RawMessage) error { return setFlag(f, kind, value) },
		}
	})
	return options
}

// flagType returns the JSON schema type of f's values, and its default as a
// value of that type.
func flagType(f *pflag.Flag) (kind string, byDefault any) {
	switch f.Value.Type() {
	case "bool":
		return "boolean", f.DefValue == "true"
	case "int":
		return "integer", json.Number(f.DefValue)
	}
	return "string", f.DefValue
}

// setFlag sets f to a JSON value, which has to be of the type kind.
func setFlag(f *pflag.Flag, kind string, value json.RawMessage) error {
	var decoded any
	if err := json.Unmarshal(value, &decoded); err != nil {
		return err
	}
	switch v := decoded.(type) {
	case bool:
		if kind == "boolean" {
			return f.Value.Set(strconv.FormatBool(v))
		}
	case float64:
		if kind == "integer" && v == math.Trunc(v) {
			return f.Value.Set(strconv.FormatFloat(v, 'f', -1, 64))
		}
	case string:
		if kind == "string" {
			return f.Value.Set(v)
		}
	}
	return fmt.Errorf("want %s", article(kind))
}

// article returns kind with the article it takes in a sentence.
func article(kind string) string {
	if kind == "integer" {
		return "an " + kind
	}
	return "a " + kind
}

// producerOptions returns the options that name a block's producer, the
// command that prints its cards. Setting one sets its field of producer.
func producerOptions(producer *source.Request) blockOptions {
	return blockOptions{
		"command": {
			schema: optionSchema{
				Type:  "array",
				Items: &itemSchema{Type: "string"},
				Description: "the program that prints the block's card messages as JSON Lines, " +
					"and its arguments, started with no shell",
			},
			set: func(value json.RawMessage) error {
				err := json.Unmarshal(value, &producer.Argv)
				if err != nil || len(producer.Argv) == 0 || producer.Argv[0] == "" {
					return errors.New("want an array of strings that starts with the program")
				}
				return nil
			},
		},
		"env": envOption(&producer.Env, "variables for the command and a list's run actions, "+
			"such as PATH, on top of the Rex server's environment"),
		"cwd": pathOption(&producer.Dir, "the folder the command and a list's run actions "+
			"start in, as an absolute path"),
	}
}

// boardOptions returns the options that name a board and say how its commands
// start. Setting one sets its field of spec.
func boardOptions(spec *boardSpec) blockOptions {
	return blockOptions{
		"file": pathOption(&spec.file,
			"the board file, the one box board takes, as an absolute path"),
		"config": {
			schema: optionSchema{
				Type: "object",
				Description: "the board itself, in place of file: " +
					"an object with the keys of a board file",
			},
			set: spec.setConfig,
		},
		"env": envOption(&spec.env, "variables for the board's commands, such as PATH, "+
			"on top of the Rex server's environment"),
		"cwd": pathOption(&spec.cwd, "the folder the board's commands start in, "+
			"as an absolute path, in place of the board file's"),
	}
}

// pathOption returns an option that sets path, which has to be absolute.
func pathOption(path *string, description string) blockOption {
	return blockOption{
		schema: optionSchema{Type: "string", Description: description},
		set: func(value json.RawMessage) error {
			err := json.Unmarshal(value, path)
			if err != nil || !filepath.IsAbs(*path) {
				return errors.New("want an absolute path")
			}
			return nil
		},
	}
}

// envOption returns an option that sets env, a list of KEY=value, from an
// object with a string for each variable.
func envOption(env *[]string, description string) blockOption {
	return blockOption{
		schema: optionSchema{
			Type: "object", Members: &itemSchema{Type: "string"}, Description: description,
		},
		set: func(value json.RawMessage) error {
			var given map[string]string
			if err := json.Unmarshal(value, &given); err != nil || given == nil {
				return errors.New("want an object of strings")
			}
			for _, name := range slices.Sorted(maps.Keys(given)) {
				if name == "" || strings.Contains(name, "=") {
					return fmt.Errorf("%q cannot name a variable", name)
				}
				*env = append(*env, name+"="+given[name])
			}
			return nil
		},
	}
}
