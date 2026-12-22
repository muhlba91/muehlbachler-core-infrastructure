package util

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog/log"
	"gopkg.in/yaml.v3"

	"github.com/muhlba91/muehlbachler-core-infrastructure/pkg/model/config/bgp"
)

// neighborExtension is the file extension of the BGP neighbor configuration files.
const neighborExtension = ".yml"

// ParseNeighborsFromFiles reads the BGP neighbor configuration files from a directory, keyed by the neighbor name.
// Mistakes which would silently drop neighbors or settings, and so delete their resources, fail.
// Hidden files are skipped.
// dir: The directory with the neighbor configuration files.
func ParseNeighborsFromFiles(dir string) (map[string]*bgp.NeighborConfig, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Err(err).Msgf("[bgp][neighbor] error reading neighbor configuration directory: %s", dir)
		return nil, err
	}

	neighbors := map[string]*bgp.NeighborConfig{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}

		full := filepath.Join(dir, e.Name())
		neighbor, pErr := parseNeighborFile(full)
		if pErr != nil {
			log.Err(pErr).Msgf("[bgp][neighbor] error parsing neighbor configuration file: %s", full)
			return nil, pErr
		}
		neighbors[neighbor.Name] = neighbor
	}

	if len(neighbors) == 0 {
		eErr := fmt.Errorf("no neighbor configuration files in %q", dir)
		log.Err(eErr).Msg("[bgp][neighbor] error reading neighbor configurations")
		return nil, eErr
	}

	return neighbors, nil
}

// parseNeighborFile decodes a neighbor configuration file. It fails on unknown keys, keys or list items without
// a value, float values, further YAML documents and a name which does not match the file name.
// path: The path of the file.
func parseNeighborFile(path string) (*bgp.NeighborConfig, error) {
	name, ok := strings.CutSuffix(filepath.Base(path), neighborExtension)
	if !ok {
		return nil, fmt.Errorf("file name must end in %q", neighborExtension)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var neighbor bgp.NeighborConfig
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	if dErr := decoder.Decode(&neighbor); dErr != nil {
		return nil, dErr
	}
	if mErr := decoder.Decode(&yaml.Node{}); !errors.Is(mErr, io.EOF) {
		return nil, errors.New("more than one YAML document")
	}

	var document yaml.Node
	if yErr := yaml.Unmarshal(b, &document); yErr != nil {
		return nil, yErr
	}
	if line := invalidLine(&document); line != 0 {
		return nil, fmt.Errorf("line %d: missing or non-integer value", line)
	}

	if neighbor.Name != name {
		return nil, fmt.Errorf("neighbor name %q does not match the file name %q", neighbor.Name, name)
	}

	return &neighbor, nil
}

// invalidLine returns the line of the first key or list item without a value, or with a float value, or 0.
// The decoder would drop the former, and truncate the latter in integer fields.
// node: The YAML node to search.
func invalidLine(node *yaml.Node) int {
	for i, child := range node.Content {
		isValue := node.Kind == yaml.SequenceNode || (node.Kind == yaml.MappingNode && i%2 == 1)
		if isValue && (child.ShortTag() == "!!null" || child.ShortTag() == "!!float") {
			return child.Line
		}
		if line := invalidLine(child); line != 0 {
			return line
		}
	}
	return 0
}
