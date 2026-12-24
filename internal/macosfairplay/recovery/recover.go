package recovery

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Progress reports bounded, non-secret recovery work. Completed and Total are
// candidate comparisons, not bytes or key material.
type Progress struct {
	Phase              string
	Completed          uint64
	Total              uint64
	RegistryCandidates int
	RecordCandidates   int
	WindowCandidates   int
}

// DataOptions contains the in-memory inputs used for runtime recovery. The
// caller retains ownership; RecoverData copies and clears its working state.
type DataOptions struct {
	SINFName string
	SINF     []byte
	KeyName  string
	KeyFile  []byte
	SIDB     []byte
	Hardware []byte
	Context  context.Context
	Progress func(Progress)
}

// LayoutEvidence records the one deterministic SIDB and SINF route that
// produced the authenticated model. It contains geometry and identifiers, not
// SIDB bytes, keys, hardware material, or decrypted license contents.
type LayoutEvidence struct {
	ContainerBytes        int    `json:"container_bytes"`
	CodecBytes            int    `json:"codec_bytes"`
	PayloadBytes          int    `json:"payload_bytes"`
	SourceBytes           int    `json:"source_bytes"`
	SelectorModulus       int    `json:"selector_modulus"`
	SelectedSlot          int    `json:"selected_slot"`
	RootCursor            int    `json:"root_cursor"`
	RootLength            int    `json:"root_length"`
	RootChildCount        int    `json:"root_child_count"`
	TreeNodes             int    `json:"tree_nodes"`
	RegistryRecords       int    `json:"registry_records"`
	RootVersion           uint32 `json:"root_version"`
	AccountVersion        uint32 `json:"account_version"`
	TypeCursor            int    `json:"type_cursor"`
	TypeLength            int    `json:"type_length"`
	SignCursor            int    `json:"sign_cursor"`
	SignLength            int    `json:"sign_length"`
	ValueCursor           int    `json:"value_cursor"`
	ValueLength           int    `json:"value_length"`
	SelectedRecordIndex   int    `json:"selected_record_index"`
	SelectedPayloadOffset int    `json:"selected_payload_offset"`
	SelectedWindowOffset  int    `json:"selected_window_offset"`
	SINFSelector          string `json:"sinf_selector"`
}

// Result is the output of one bounded enrollment recovery.
type Result struct {
	EnrollmentModel           []byte
	StateSHA256               string
	Iterations                int
	DecodedRegistryCandidates int
	Layout                    LayoutEvidence
}

var recoveryMu sync.Mutex

// ErrInvalidLicense indicates that the IPA's signed FairPlay keyfile failed
// validation independently of the supplied SIDB state.
var ErrInvalidLicense = errors.New("invalid signed FairPlay keyfile")

// ErrEnrollmentNotFound indicates that the IPA's exact user/key selector is
// not present in the decoded local SIDB tree.
var ErrEnrollmentNotFound = errors.New("matching SIDB enrollment not found")

// RecoverData derives a selector-bound enrollment model without recording any
// account or model state on disk.
func RecoverData(options DataOptions) (Result, error) {
	recoveryMu.Lock()
	defer recoveryMu.Unlock()
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if options.SINFName == "" || options.KeyName == "" || len(options.SINF) == 0 || len(options.KeyFile) == 0 || len(options.SIDB) == 0 {
		return Result{}, fmt.Errorf("runtime recovery requires SINF, signed keyfile, and SIDB data")
	}
	if len(options.Hardware) != 6 {
		return Result{}, fmt.Errorf("runtime recovery hardware identity must contain six bytes")
	}
	inputs := &currentRecoveryInputs{
		files: map[string][]byte{
			options.SINFName: append([]byte(nil), options.SINF...),
			options.KeyName:  append([]byte(nil), options.KeyFile...),
			"SC Info.sidb":   append([]byte(nil), options.SIDB...),
		},
		hardware: append([]byte(nil), options.Hardware...),
	}
	defer inputs.clear()
	return recoverLoaded(ctx, inputs, options.Progress)
}

func recoverLoaded(ctx context.Context, inputs *currentRecoveryInputs, progress func(Progress)) (Result, error) {
	if progress != nil {
		progress(Progress{Phase: "load-inputs"})
	}
	if _, err := validateCurrentSUPFFiles(inputs.files); err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalidLicense, err)
	}
	if progress != nil {
		progress(Progress{Phase: "decode-sidb"})
	}
	registries, digest, iterations, layout, err := deriveCurrentSelectionRegistryCandidatesWithEvidence(inputs.files, inputs.hardware)
	if err != nil {
		return Result{}, err
	}
	pack, route, err := currentEnrollmentPackWithContextEvidence(ctx, inputs.files, registries, inputs.hardware, progress)
	if err != nil {
		clearDecodedSIDBRegistryCandidates(registries)
		return Result{}, err
	}
	layout.RootVersion = route.RootVersion
	layout.AccountVersion = route.AccountVersion
	layout.TypeCursor, layout.TypeLength = route.TypeCursor, route.TypeLength
	layout.SignCursor, layout.SignLength = route.SignCursor, route.SignLength
	layout.ValueCursor, layout.ValueLength = route.ValueCursor, route.ValueLength
	layout.SelectedRecordIndex = route.SelectedRecordIndex
	layout.SelectedPayloadOffset = route.SelectedPayloadOffset
	layout.SelectedWindowOffset = route.SelectedWindowOffset
	layout.SINFSelector = route.SINFSelector
	clearDecodedSIDBRegistryCandidates(registries)
	return Result{
		EnrollmentModel: pack, StateSHA256: digest, Iterations: iterations,
		DecodedRegistryCandidates: len(registries), Layout: layout,
	}, nil
}
