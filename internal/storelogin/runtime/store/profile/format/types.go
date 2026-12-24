// Package format defines the portable Store runtime profile.
package format

import "strconv"

const CurrentRevision = "3"

const (
	EntryStoreGlobalClose = "store-global-close"
	EntryStoreGlobalInit  = "store-global-init"
	EntryStoreKBSync      = "store-kbsync"
	EntryKeyBagImport     = "keybag-import"
	EntryADIStart         = "adi-start"
	EntryADIEnd           = "adi-end"
	EntryADIOTP           = "adi-otp"
	EntryKextStart        = "kext-start"
	EntryKextSetup        = "kext-setup"
	EntryKextInit         = "kext-init"
	EntryKextMessage      = "kext-message"
)

type Method struct {
	Selector    string
	Address     uint64
	ClassMethod bool
	Types       string
}
type Class struct {
	MetaAddress uint64
	Name        string
	Address     uint64
	Super       string
	Size        uint64
	Ivars       map[string]uint64
	Methods     []Method
}
type Call struct {
	Address          uint64
	Symbol, Selector string
	SelectorAddress  uint64
}
type Page struct{ Address, Offset uint64 }
type Constant struct {
	IsBoolean bool `json:",omitempty"`
	Boolean   bool `json:",omitempty"`
	Kind      string
	Text      string            `json:",omitempty"`
	Number    int64             `json:",omitempty"`
	Entries   map[string]uint64 `json:",omitempty"`
	Items     []uint64          `json:",omitempty"`
}
type DictionaryLayout struct{ Metadata, KeyStride, ValueStride uint64 }
type MetadataPatch struct {
	Address uint64
	Data    []byte
}
type RuntimeEntries struct {
	Commerce                map[string]uint64
	ADIDMain, FairPlayDMain uint64
	FairPlayKext            map[string]uint64
	FairPlayKextPageOffset  uint64
}
type Profile struct {
	Revision                                                 string
	ProductVersion, ProductBuildVersion, ProductType         string
	RuntimeEntries                                           RuntimeEntries
	Bridges                                                  map[string]uint64
	ObjCMetadata                                             map[string]uint64
	SwiftSingletons                                          map[string]uint64
	MetadataPatches                                          []MetadataPatch
	SwiftForeign                                             map[string]uint64
	PluginUUID                                               string
	SwiftDictionaries                                        map[string]DictionaryLayout
	SharedCacheFunctions, SharedCacheSlots                   map[uint64]string
	SwiftGlobals, SwiftTypes, SwiftWitnesses, SwiftAccessors map[string]uint64
	Symbols                                                  map[string]uint64
	Features                                                 map[string]bool
	Constants                                                map[string]Constant
	UUID                                                     string
	Classes                                                  []Class
	Calls                                                    []Call
	Strings                                                  map[string]string
	Pages                                                    []Page
}

// WitnessKey distinguishes conformances instantiated for different generic types.
func WitnessKey(descriptor, metadata uint64) string {
	return strconv.FormatUint(descriptor, 10) + ":" + strconv.FormatUint(metadata, 10)
}
