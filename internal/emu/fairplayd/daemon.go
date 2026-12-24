package fairplayd

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"os"
	"strings"
	"sync"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/unicorn"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/machimage"
)

const (
	daemonBase = uint64(0x0000_0001_0000_0000)
	stubBase   = uint64(0x0000_0020_0000_0000)
	stubSize   = uint64(2 << 20)
	dataBase   = stubBase + stubSize
	dataSize   = uint64(2 << 20)
	heapBase   = uint64(0x0000_0030_0000_0000)
	// Large App Store executables are mapped into the same arena as CoreFP's
	// process heap. Example's main image alone is about 336 MiB and arrives
	// after roughly 338 MiB of daemon allocations, so a 512 MiB arena rejects a
	// valid mmap before FairPlay sees the executable.
	heapSize           = uint64(1 << 30)
	stackBase          = uint64(0x0000_0040_0000_0000)
	stackSize          = uint64(16 << 20)
	stopBase           = uint64(0x0000_0050_0000_0000)
	pageSize           = uint64(0x1000)
	stubStride         = uint64(16)
	maximumCopy        = uint64(64 << 20)
	maximumFileMapping = heapSize - uint64(8<<20)
	// Unicorn wall timers can report premature expiration when many engines
	// execute concurrently. Deterministic instruction limits remain isolated
	// per engine and still bound accidental guest loops.
	emulationInstructionLimit = uint64(1_000_000_000)
)

var arm64Return = []byte{0xc0, 0x03, 0x5f, 0xd6}

// Daemon owns an ARM64 Unicorn instance containing pinned macOS fairplayd.
type Daemon struct {
	engine *unicorn.Engine
	hook   *unicorn.Hook
	hooks  []*unicorn.Hook
	entry  uint64

	mu              sync.Mutex
	nextStub        uint64
	nextData        uint64
	nextHeap        uint64
	stubs           map[uint64]string
	bound           map[string]uint64
	fault           error
	callback        uint64
	callbackInfo    uint64
	callbacks       []registeredCallback
	pendingName     string
	ready           bool
	closed          bool
	recent          []string
	response        *Response
	responseAddress uint64
	once            map[uint64]struct{}
	onceReturn      uint64
	onceCallers     []uint64
	nextPort        uint32
	nextFile        uint64
	files           map[uint64]*os.File
	unlinked        map[string]struct{}
	overlayPath     string
	ioIterators     map[uint32]bool
	cfData          map[uint64][]byte
	cfNumbers       map[uint64]int64
	sha1Contexts    map[uint64]hash.Hash
	errnoAddress    uint64
	entitlements    map[string]string
	activeMessageID uint32
	deviceProductID []byte
	machineID       []byte
	randomState     uint64
	iokitBridge     IOKitBridge
	context         context.Context
}

// Options describes the narrow machine state exposed to emulated fairplayd.
type Options struct {
	DeviceProductID []byte
	MachineID       []byte
}

type registeredCallback struct {
	name      string
	function  uint64
	context   uint64
	reference uint64
	port      uint32
}

// Response is the fairplayd MIG reply consumed by FairPlayIOKit.
type Response struct {
	Message []byte
	OOL1    []byte
	OOL2    []byte
}

const deterministicFairPlayUnixTime = uint64(1791660000)

func fairPlayRandomSeed(options Options) uint64 {
	hash := sha256.New()
	_, _ = hash.Write([]byte("hermes-fairplayd-random-v1"))
	_, _ = hash.Write(options.MachineID)
	_, _ = hash.Write(options.DeviceProductID)
	digest := hash.Sum(nil)
	seed := binary.LittleEndian.Uint64(digest[:8])
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return seed
}

func (d *Daemon) nextRandom() uint32 {
	value := d.randomState
	value ^= value >> 12
	value ^= value << 25
	value ^= value >> 27
	d.randomState = value
	return uint32(value * 0x2545f4914f6cdd1d)
}

// New loads the pinned macOS fairplayd image into Unicorn.
func New(ctx context.Context, image []byte, options Options) (*Daemon, error) {
	if err := validateDaemonInputs(ctx, image, options); err != nil {
		return nil, err
	}
	daemonImage, err := machimage.Open("fairplayd", image)
	if err != nil {
		return nil, fmt.Errorf("open fairplayd image: %w", err)
	}
	engine, err := unicorn.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create fairplayd Unicorn engine: %w", err)
	}
	overlayPath, err := os.MkdirTemp("", "hermes-fairplayd-fs-")
	if err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("create mobile fairplayd filesystem overlay: %w", err)
	}
	daemon := newDaemon(engine, ctx, overlayPath, options)
	complete := false
	defer func() {
		if !complete {
			_ = daemon.Close()
		}
	}()
	if err := daemon.loadImage(daemonImage); err != nil {
		return nil, err
	}
	complete = true
	return daemon, nil
}

func validateDaemonInputs(ctx context.Context, image []byte, options Options) error {
	if ctx == nil {
		return errors.New("fairplayd context is nil")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("create fairplayd emulator: %w", err)
	}
	if len(image) == 0 {
		return errors.New("fairplayd image is empty")
	}
	if len(options.DeviceProductID) != 0 && len(options.DeviceProductID) != 20 {
		return errors.New("FairPlay device product ID must contain exactly 20 bytes")
	}
	if len(options.MachineID) != 6 {
		return errors.New("FairPlay machine identity must contain six bytes")
	}
	return nil
}

func newDaemon(engine *unicorn.Engine, ctx context.Context, overlayPath string, options Options) *Daemon {
	return &Daemon{
		engine:          engine,
		nextStub:        stubBase,
		nextData:        dataBase,
		nextHeap:        heapBase,
		stubs:           make(map[uint64]string),
		bound:           make(map[string]uint64),
		once:            make(map[uint64]struct{}),
		nextPort:        0x4650,
		nextFile:        20,
		files:           make(map[uint64]*os.File),
		unlinked:        make(map[string]struct{}),
		overlayPath:     overlayPath,
		ioIterators:     make(map[uint32]bool),
		cfData:          make(map[uint64][]byte),
		cfNumbers:       make(map[uint64]int64),
		sha1Contexts:    make(map[uint64]hash.Hash),
		deviceProductID: append([]byte(nil), options.DeviceProductID...),
		machineID:       append([]byte(nil), options.MachineID...),
		randomState:     fairPlayRandomSeed(options),
		context:         ctx,
	}
}

func (d *Daemon) loadImage(image *machimage.Image) error {
	for _, region := range []struct {
		address uint64
		size    uint64
	}{
		{stubBase, stubSize},
		{dataBase, dataSize},
		{heapBase, heapSize},
		{stackBase, stackSize},
		{stopBase, pageSize},
	} {
		if err := d.engine.MemMap(region.address, region.size); err != nil {
			return fmt.Errorf("map mobile fairplayd runtime at %#x: %w", region.address, err)
		}
	}
	if err := d.engine.MemWrite(stopBase, arm64Return); err != nil {
		return fmt.Errorf("write mobile fairplayd stop instruction: %w", err)
	}
	hook, err := d.engine.AddCodeHook(stubBase, stubBase+stubSize-1, d.handleStub)
	if err != nil {
		return fmt.Errorf("install mobile fairplayd service hook: %w", err)
	}
	d.hook = hook
	if err := image.Relocate(daemonBase, d.resolve); err != nil {
		return fmt.Errorf("relocate mobile fairplayd: %w", err)
	}
	if err := image.Load(d.engine); err != nil {
		return fmt.Errorf("load mobile fairplayd: %w", err)
	}
	if err := d.installInstructionShims(image.ARM64InstructionShims(daemonBase)); err != nil {
		return err
	}
	d.entry, err = image.Entry(daemonBase)
	if err != nil {
		return fmt.Errorf("find mobile fairplayd entry point: %w", err)
	}
	return nil
}

// AttachIOKitBridge connects the daemon to the verified FairPlayIOKit bridge.
func (d *Daemon) AttachIOKitBridge(bridge IOKitBridge) error {
	if d == nil || bridge == nil {
		return errors.New("FairPlay startup bridge is unavailable")
	}
	d.iokitBridge = bridge
	return nil
}

// Start runs fairplayd until it registers its Mach-port callback and enters
// its run loop. It intentionally does not call any host FairPlay service.
func (d *Daemon) Start(ctx context.Context) error {
	if d == nil || d.engine == nil {
		return errors.New("fairplayd emulator is unavailable")
	}
	if ctx == nil {
		return errors.New("fairplayd context is nil")
	}
	d.resetStartState()
	program, err := d.copyData([]byte(pins.FairPlayDImage + "\x00"))
	if err != nil {
		return err
	}
	argv := make([]byte, 16)
	binary.LittleEndian.PutUint64(argv, program)
	argvAddress, err := d.copyData(argv)
	if err != nil {
		return err
	}
	if err := d.initializeStartRegisters(argvAddress); err != nil {
		return err
	}
	if err := d.engine.StartCounted(d.entry, stopBase, emulationInstructionLimit); err != nil {
		return d.startError(err)
	}
	return d.validateStarted()
}

func (d *Daemon) resetStartState() {
	d.mu.Lock()
	d.fault, d.callback, d.callbackInfo, d.callbacks, d.pendingName, d.ready = nil, 0, 0, nil, "", false
	d.mu.Unlock()
}

func (d *Daemon) initializeStartRegisters(argvAddress uint64) error {
	for register, value := range map[int]uint64{
		unicorn.RegARM64X0: 1,
		unicorn.RegARM64X1: argvAddress,
		unicorn.RegARM64X2: 0,
		unicorn.RegARM64X3: 0,
		unicorn.RegARM64SP: stackBase + stackSize - 16,
		unicorn.RegARM64LR: stopBase,
	} {
		if err := d.engine.RegWrite(register, value); err != nil {
			return fmt.Errorf("initialize fairplayd register: %w", err)
		}
	}
	return nil
}

func (d *Daemon) startError(executionErr error) error {
	pc, readErr := d.engine.RegRead(unicorn.RegARM64PC)
	d.mu.Lock()
	recent := append([]string(nil), d.recent...)
	d.mu.Unlock()
	trace := strings.Join(recent, ", ")
	if readErr == nil {
		return fmt.Errorf("execute fairplayd at PC %#x after imports [%s]: %w", pc, trace, executionErr)
	}
	return fmt.Errorf("execute fairplayd: %w", executionErr)
}

func (d *Daemon) validateStarted() error {
	d.mu.Lock()
	fault := d.fault
	callback := d.callback
	ready := d.ready
	d.mu.Unlock()
	if fault != nil {
		return fault
	}
	if !ready || callback == 0 {
		x0, _ := d.engine.RegRead(unicorn.RegARM64X0)
		return fmt.Errorf(
			"fairplayd exited with x0=%#x before entering its run loop after imports [%s]",
			x0,
			strings.Join(d.recent, ", "),
		)
	}
	return nil
}
