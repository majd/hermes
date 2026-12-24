package recovery

import (
	"fmt"

	"github.com/majd/hermes/internal/macosfairplay/fairplay"
)

// taggedSIDBRoute is a structural selection only; it neither authenticates the
// record nor establishes that a real enrollment follows this route.
type taggedSIDBRoute struct {
	Version        sidbSchemaVersion
	AccountVersion sidbSchemaVersion
	TypeCursor     int
	TypeLength     int
	SignCursor     int
	SignLength     int
	ValueCursor    int
	ValueLength    int
	RecordIndex    int
	Record         decodedSIDBRecord
	Window         [decodedSIDBPayloadBytes]byte
}

func (t *decodedSIDBTaggedTree) rejectTags(parent int, tags ...string) error {
	for _, index := range t.children[parent] {
		for _, tag := range tags {
			if t.Nodes[index].Tag == tag {
				return fmt.Errorf("unsupported SIDB route tag %q", tag)
			}
		}
	}
	return nil
}

func (t *decodedSIDBTaggedTree) uniqueTag(parent int, tag string, identifier *uint32) (*decodedSIDBTaggedNode, error) {
	var match *decodedSIDBTaggedNode
	for _, index := range t.children[parent] {
		node := &t.Nodes[index]
		if node.Tag != tag || identifier != nil && (!node.HasIdentifier || node.Identifier != *identifier) {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("duplicate SIDB route tag %q", tag)
		}
		match = node
	}
	if match != nil {
		return match, nil
	}
	if identifier != nil && (tag == "user" || tag == "key ") {
		return nil, fmt.Errorf("%w: missing %q selector %#x", ErrEnrollmentNotFound, tag, *identifier)
	}
	return nil, fmt.Errorf("missing SIDB route tag %q", tag)
}

// selectTaggedSIDBRoute selects a bounded decoded tree path. The caller
// supplies the hardware-derived tag decoder and decoded body.
func selectTaggedSIDBRoute(decode sidbTagDecoder, sinf, body []byte, rootCursor int) (taggedSIDBRoute, error) {
	var result taggedSIDBRoute
	parsed, err := parseRecoverySINF(sinf)
	if err != nil {
		return result, fmt.Errorf("invalid SINF: %w", err)
	}
	tree, err := parseDecodedSIDBTaggedTree(body, rootCursor, decode)
	if err != nil {
		return result, err
	}
	if tree.Nodes[0].Tag != "sean" {
		return result, fmt.Errorf("unsupported SIDB root tag")
	}
	if err := tree.rejectTags(0, "divi"); err != nil {
		return result, err
	}
	key, err := selectTaggedAccountRoute(&result, tree, body, parsed.selector)
	if err != nil {
		return taggedSIDBRoute{}, err
	}
	start, err := selectTaggedKeyRoute(&result, tree, body, key)
	if err != nil {
		return taggedSIDBRoute{}, err
	}
	if err := selectTaggedRegistryRecord(&result, body, rootCursor, start); err != nil {
		return taggedSIDBRoute{}, err
	}
	copy(result.Window[:], body[start:start+len(result.Window)])
	return result, nil
}

func selectTaggedAccountRoute(result *taggedSIDBRoute, tree *decodedSIDBTaggedTree, body []byte, selector fairplay.SINFSelector) (*decodedSIDBTaggedNode, error) {
	one := uint32(1)
	version, err := tree.uniqueTag(0, "vers", &one)
	if err != nil {
		return nil, err
	}
	if version.ChildCount != 0 {
		return nil, fmt.Errorf("SIDB version is not a leaf")
	}
	result.Version, err = readSIDBSchemaVersion(body, version.Offset, version.Length)
	if err != nil {
		return nil, err
	}
	group, err := tree.uniqueTag(0, "grup", nil)
	if err != nil {
		return nil, err
	}
	user, err := tree.uniqueTag(tree.byCursor[group.Offset], "user", &selector.User)
	if err != nil {
		return nil, err
	}
	accountVersion, err := tree.uniqueTag(tree.byCursor[user.Offset], "vers", &one)
	if err != nil {
		return nil, err
	}
	if accountVersion.ChildCount != 0 {
		return nil, fmt.Errorf("SIDB account version is not a leaf")
	}
	result.AccountVersion, err = readSIDBSchemaVersion(body, accountVersion.Offset, accountVersion.Length)
	if err != nil {
		return nil, err
	}
	if result.AccountVersion != sidbSchemaVersion10002 && result.AccountVersion != sidbSchemaVersion10102 {
		return nil, fmt.Errorf("unsupported SIDB account version")
	}
	if err := tree.rejectTags(tree.byCursor[user.Offset], "gval"); err != nil {
		return nil, err
	}
	key, err := tree.uniqueTag(tree.byCursor[user.Offset], "key ", &selector.Key)
	if err != nil {
		return nil, err
	}
	return key, nil
}

func selectTaggedKeyRoute(result *taggedSIDBRoute, tree *decodedSIDBTaggedTree, body []byte, key *decodedSIDBTaggedNode) (int, error) {
	one := uint32(1)
	keyIndex := tree.byCursor[key.Offset]
	typeNode, err := tree.uniqueTag(keyIndex, "type", &one)
	if err != nil {
		return 0, err
	}
	if err := validateTaggedLeaf(typeNode, 24, "type"); err != nil {
		return 0, err
	}
	result.TypeCursor, result.TypeLength = typeNode.Offset, typeNode.Length
	sign, err := tree.uniqueTag(keyIndex, "sign", &one)
	if err != nil {
		return 0, err
	}
	if err := validateTaggedLeaf(sign, 148, "sign"); err != nil {
		return 0, err
	}
	result.SignCursor, result.SignLength = sign.Offset, sign.Length
	if err := tree.rejectTags(keyIndex, "salt", "iviv", "dong"); err != nil {
		return 0, err
	}
	value, err := tree.uniqueTag(keyIndex, "valu", nil)
	if err != nil {
		return 0, err
	}
	first, err := tree.firstChild(key.Offset)
	if err != nil || first == nil || first.Offset != value.Offset {
		return 0, fmt.Errorf("SIDB first key child is not valu")
	}
	if err := validateTaggedLeaf(value, decodedSIDBNodeHeaderBytes+decodedSIDBPayloadBytes, "value"); err != nil {
		return 0, err
	}
	result.ValueCursor, result.ValueLength = value.Offset, value.Length
	start := value.Offset + decodedSIDBNodeHeaderBytes
	if start > len(body) || len(body)-start < len(result.Window) {
		return 0, fmt.Errorf("SIDB value window exceeds body")
	}
	return start, nil
}

func validateTaggedLeaf(node *decodedSIDBTaggedNode, length int, name string) error {
	if node.ChildCount != 0 || node.Length != length {
		return fmt.Errorf("unsupported SIDB %s leaf geometry", name)
	}
	return nil
}

func selectTaggedRegistryRecord(result *taggedSIDBRoute, body []byte, rootCursor, start int) error {
	registry, err := parseDecodedSIDBRegistry(body, rootCursor)
	if err != nil {
		return err
	}
	found := false
	for i, record := range registry.Records {
		if record.SourceOffset == start {
			if found {
				return fmt.Errorf("duplicate SIDB record offset")
			}
			result.RecordIndex, result.Record, found = i, record, true
		}
	}
	if !found {
		return fmt.Errorf("SIDB value is not a registry record")
	}
	return nil
}
