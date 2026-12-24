// Package emulator is the Objective-C runtime bridge for the pinned Store image.
package emulator

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/blacktop/go-macho"
	"github.com/majd/hermes/internal/sap/unicorn"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/machimage"
	storeprofile "github.com/majd/hermes/internal/storelogin/runtime/store/profile"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

const heapBase = uint64(0x400000000000)
const heapSize = uint64(64 << 20)
const stackBase = uint64(0x500000000000)
const stackSize = uint64(8 << 20)
const returnPC = uint64(0x100000000)

type Method = profileformat.Method
type Class = profileformat.Class
type Call = profileformat.Call
type Page = profileformat.Page
type Constant = profileformat.Constant
type DictionaryLayout = profileformat.DictionaryLayout
type MetadataPatch = profileformat.MetadataPatch
type Profile = profileformat.Profile

type Object struct {
	Class      string
	Value      any
	Properties map[string]uint64
}
type timer struct{ at, block uint64 }
type taskLocalBinding struct{ key, value uint64 }
type Runtime struct {
	lastResponse                             *http.Response
	transportError                           error
	streamResponse, noRedirects, authRequest bool

	taskLocalFrames             map[uint64][]taskLocalBinding
	transport                   func(*http.Request) (*http.Response, error)
	xpcSyncHandler              func(string, []byte) ([]byte, error)
	inflaters                   map[uint64]*inflateStream
	responseHeaders             map[uint64]http.Header
	tasks                       map[uint64]*asyncTask
	currentTask                 *asyncTask
	nullObject                  uint64
	associations                map[uint64]map[uint64]uint64
	currentQueue, selectedQueue uint64
	preferences                 map[string]uint64
	notificationCenter          uint64
	observers                   map[uint64]*Object
	pendingQueues               map[uint64]uint64
	allocations                 map[uint64]uint64
	ctx                         context.Context
	codeRanges                  [][2]uint64
	steps                       uint64
	timers                      []timer
	callbacks                   map[uint64]func()
	pending                     []uint64
	hardwareID                  []byte
	engine                      *unicorn.Engine
	profile                     Profile
	classes                     map[string]*Class
	classNames                  map[uint64]string
	methods                     map[string]uint64
	calls                       map[uint64]Call
	selectors                   map[uint64]string
	selectorAddresses           map[string]uint64
	objects                     map[uint64]*Object
	pages                       map[uint64]bool
	cursor                      uint64
	fault                       error
	trace                       []string

	entries map[uint64]string
	hook    *unicorn.Hook
}

func Open(ctx context.Context, imageData []byte, prepared storeprofile.Data) (*Runtime, error) {
	return open(ctx, imageData, prepared, false)
}

// open optionally guards accesses against the exported page set. Validation and
// production use the same grouped mappings to stay within Unicorn section limits.
func open(ctx context.Context, imageData []byte, prepared storeprofile.Data, strict bool) (*Runtime, error) {
	metadata, imageInputs, err := runtimeInputs(ctx, imageData, prepared)
	if err != nil {
		return nil, err
	}
	engine, err := unicorn.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("prepare store runtime: %w", err)
	}
	r := metadata.newRuntime()
	r.engine = engine
	r.ctx = ctx
	r.callbacks = map[uint64]func(){}
	ready := false
	defer func() {
		if !ready {
			_ = r.Close()
		}
	}()
	images, err := r.loadImages(imageInputs)
	if err != nil {
		return nil, err
	}
	if err := r.loadProfile(ctx, prepared.Pages, strict); err != nil {
		return nil, err
	}
	if err := r.patchImages(images); err != nil {
		return nil, err
	}
	r.hook, err = engine.AddCodeHook(0, ^uint64(0), r.step)
	if err != nil {
		return nil, fmt.Errorf("prepare store runtime: %w", err)
	}
	ready = true
	return r, nil
}

func runtimeInputs(ctx context.Context, imageData []byte, prepared storeprofile.Data) (*runtimeMetadata, map[string][]byte, error) {
	if ctx == nil {
		return nil, nil, errors.New("emulator context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, fmt.Errorf("prepare store runtime: %w", err)
	}
	metadata, err := cachedMetadata.load(ctx, prepared.Metadata)
	if err != nil {
		return nil, nil, fmt.Errorf("prepare store runtime: %w", err)
	}
	frameworkUUID, err := imageUUID(imageData)
	if err != nil || frameworkUUID != metadata.profile.UUID {
		return nil, nil, errors.New("AppleMediaServices does not match the generated Store profile")
	}
	inputs := map[string][]byte{"AppleMediaServices": imageData}
	if metadata.profile.PluginUUID != "" {
		pluginUUID, pluginErr := imageUUID(prepared.Plugin)
		if pluginErr != nil || pluginUUID != metadata.profile.PluginUUID {
			return nil, nil, errors.New("authentication plugin does not match the generated Store profile")
		}
		inputs["AMSAccountAuthenticationPlugin"] = prepared.Plugin
	}
	return metadata, inputs, nil
}

func (r *Runtime) loadImages(inputs map[string][]byte) ([]*machimage.Image, error) {
	for _, region := range [][2]uint64{{heapBase, heapSize}, {stackBase, stackSize}, {returnPC, 4096}} {
		if err := r.MemMap(region[0], region[1]); err != nil {
			return nil, fmt.Errorf("prepare store runtime: %w", err)
		}
	}
	images := make([]*machimage.Image, 0, len(inputs))
	for name, data := range inputs {
		image, err := machimage.OpenShared(name, data)
		if err != nil {
			return nil, fmt.Errorf("prepare store runtime: %w", err)
		}
		if err = image.PreparePrelinked(nil, func(symbol string) (uint64, error) { return 0, fmt.Errorf("unexpected relocation %s", symbol) }); err != nil {
			return nil, fmt.Errorf("prepare store runtime: %w", err)
		}
		if err = image.Load(r); err != nil {
			return nil, fmt.Errorf("prepare store runtime: %w", err)
		}
		images = append(images, image)
	}
	return images, nil
}

func (r *Runtime) loadProfile(ctx context.Context, pageData []byte, strict bool) error {
	addresses := r.profileAddresses()
	if strict {
		allowed := maps.Clone(r.pages)
		for _, address := range addresses {
			allowed[address] = true
		}
		if err := r.engine.GuardMemory(func(address, size uint64) error { return checkProfileAccess(allowed, address, size) }); err != nil {
			return fmt.Errorf("guard Store memory: %w", err)
		}
	}
	regions, err := groupPages(addresses)
	if err != nil {
		return fmt.Errorf("prepare store runtime: %w", err)
	}
	for _, region := range regions {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("prepare store runtime: %w", err)
		}
		if err := r.MemMap(region.address, region.size); err != nil {
			return fmt.Errorf("prepare store runtime: %w", err)
		}
	}
	if err := writeProfilePages(r, r.profile.Pages, pageData); err != nil {
		return fmt.Errorf("prepare store runtime: %w", err)
	}
	return r.installProfileCalls()
}

func (r *Runtime) profileAddresses() []uint64 {
	addresses := make([]uint64, 0, len(r.profile.Pages))
	for _, page := range r.profile.Pages {
		if !r.pages[page.Address] {
			addresses = append(addresses, page.Address)
		}
	}
	for _, call := range r.profile.Calls {
		if page := call.Address &^ 4095; !r.pages[page] {
			addresses = append(addresses, page)
		}
	}
	return addresses
}

func (r *Runtime) installProfileCalls() error {
	for _, call := range r.profile.Calls {
		page := call.Address &^ 4095
		if !r.pages[page] {
			if err := r.MemMap(page, 4096); err != nil {
				return fmt.Errorf("prepare store runtime: %w", err)
			}
		}
		if err := r.MemWrite(call.Address, []byte{0xc0, 0x03, 0x5f, 0xd6}); err != nil {
			return fmt.Errorf("prepare store runtime: %w", err)
		}
	}
	return nil
}

func (r *Runtime) patchImages(images []*machimage.Image) error {
	for _, image := range images {
		r.codeRanges = append(r.codeRanges, image.InstructionRanges()...)
		for _, symbol := range image.Symbols() {
			if err := r.patchIvar(symbol.Name, symbol.Value); err != nil {
				return err
			}
		}
	}
	for _, patch := range r.profile.MetadataPatches {
		if err := r.MemWrite(patch.Address, patch.Data); err != nil {
			return fmt.Errorf("prepare store runtime: %w", err)
		}
	}
	return nil
}

func (r *Runtime) patchIvar(name string, address uint64) error {
	if !strings.HasPrefix(name, "_OBJC_IVAR_$_") {
		return nil
	}
	parts := strings.SplitN(strings.TrimPrefix(name, "_OBJC_IVAR_$_"), ".", 2)
	if len(parts) != 2 || r.classes[parts[0]] == nil {
		return nil
	}
	offset, ok := r.classes[parts[0]].Ivars[parts[1]]
	if !ok {
		return nil
	}
	data := make([]byte, 4)
	binary.LittleEndian.PutUint32(data, uint32(offset))
	if err := r.MemWrite(address, data); err != nil {
		return fmt.Errorf("prepare store runtime: %w", err)
	}
	return nil
}

func imageUUID(data []byte) (string, error) {
	file, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	defer file.Close()
	return file.UUID().String(), nil
}
func methodKey(class, selector string, meta bool) string {
	prefix := "-"
	if meta {
		prefix = "+"
	}
	return prefix + "[" + class + " " + selector + "]"
}
func (r *Runtime) Close() error {
	if r.engine == nil {
		return nil
	}
	clear(r.objects)
	clear(r.callbacks)
	clear(r.responseHeaders)
	clear(r.inflaters)
	clear(r.preferences)
	clear(r.associations)
	clear(r.observers)
	clear(r.tasks)
	r.pending = nil
	r.timers = nil
	err := r.engine.Close()
	r.engine = nil
	if err != nil {
		return fmt.Errorf("close store runtime: %w", err)
	}
	return nil
}
func (r *Runtime) MemMap(address, size uint64) error {
	overlap := false
	for page := address; page < address+size; page += 4096 {
		overlap = overlap || r.pages[page]
	}
	if !overlap {
		if err := r.engine.MemMap(address, size); err != nil {
			return fmt.Errorf("map guest memory: %w", err)
		}
		for page := address; page < address+size; page += 4096 {
			r.pages[page] = true
		}
		return nil
	}
	for page := address; page < address+size; {
		if r.pages[page] {
			page += 4096
			continue
		}
		end := page + 4096
		for end < address+size && !r.pages[end] {
			end += 4096
		}
		if err := r.engine.MemMap(page, end-page); err != nil {
			return fmt.Errorf("map guest memory: %w", err)
		}
		for ; page < end; page += 4096 {
			r.pages[page] = true
		}
	}
	return nil
}
