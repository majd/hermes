// Package pins is the single maintenance surface for external artifacts,
// Apple service identities, and exact-build values used by Hermes. When a
// restore URL changes, update its artifact fingerprints and run the Store
// profile generator before building.
package pins

const (
	// Restore images and manifest schema.
	MobileRestoreURL = "https://updates.cdn-apple.com/2025FallFCS/fullrestores/082-66096/707970EC-E476-4C19-9588-0865276218F0/iPhone10,3,iPhone10,6_16.7.12_20H364_Restore.ipsw"
	MacOSRestoreURL  = "https://updates.cdn-apple.com/2026FallFCS/59241290-5d51-4ca8-9df4-31624b9a4eac/UniversalMac_27.0.1_26A434_Restore.ipsw"

	ManifestBuildManifest = "BuildManifest.plist"
	ManifestOS            = "OS"
	ManifestSystemOS      = "Cryptex1,SystemOS"
	ManifestKernelCache   = "KernelCache"
	ManifestDeviceTree    = "DeviceTree"

	// Apple image paths and exact-build identities.
	AppleMediaServicesImage = "/System/Library/PrivateFrameworks/AppleMediaServices.framework/Versions/A/AppleMediaServices"
	ARM64SharedCachePath    = "/System/Library/dyld/dyld_shared_cache_arm64e"
	CoreADIImage            = "/System/Library/PrivateFrameworks/CoreADI.framework/Versions/A/adid"
	CommerceImage           = "/System/Library/PrivateFrameworks/CommerceKit.framework/Versions/A/Resources/commerce"
	CoreFPImage             = "/System/Library/PrivateFrameworks/CoreFP.framework/Versions/A/CoreFP"
	CoreFPICXSImage         = "/System/Library/PrivateFrameworks/CoreFP.framework/Versions/A/Resources/CoreFP.icxs"
	FairPlayDImage          = "/System/Library/PrivateFrameworks/CoreFP.framework/Versions/A/fairplayd"
	AuthenticationPlugin    = "/System/Library/Accounts/Authentication/AMSAccountAuthenticationPlugin.bundle/Contents/MacOS/AMSAccountAuthenticationPlugin"
	FairPlayKextIdentifier  = "com.apple.driver.FairPlayIOKit"
	CoreFPVirtualPath       = "/System/Library/PrivateFrameworks/CoreFP.framework/CoreFP"
	CommerceVirtualPath     = "/System/Library/PrivateFrameworks/CommerceKit.framework/Versions/A/Resources/commerce"
	ObjectiveCLibraryPath   = "/usr/lib/libobjc.A.dylib"
	WebKitFrameworkPath     = "/System/Library/Frameworks/WebKit.framework"
	FeatureFlagsDirectory   = "/System/Library/FeatureFlags/Domain/"

	MacOSKernelCollectionBase = uint64(0xfffffe0007004000)
	AppleMediaServicesVersion = "22625.1.29.11.28"
	StoreDeviceClass          = "Mac"
	StoreMachineArchitecture  = "arm64"

	KextStartSymbol       = "__Z14LSKDKext_startv"
	KextSetupSymbol       = "_cmam7f"
	KextInitSymbol        = "__ZN30com_apple_driver_FairPlayIOKit11Trped0719abEPPvjS0_"
	KextMessageSymbol     = "_PRnut72j9"
	KextOpenSymbol        = "_fcHfFIGhsx"
	KextPageDecryptSymbol = "_EQlZPp"

	// Client software personas.
	ConfiguratorDefaultVersion  = "2.17"
	ConfiguratorDefaultWebKit   = "0620.1.16.11.6"
	ConfiguratorPurchaseVersion = "2.18"
	ConfiguratorPurchaseWebKit  = "0620.2.4.11.6"
	ConfiguratorLoginVersion    = "2.21"
	ConfiguratorLoginWebKit     = "0625.2.5.11.6"
	AnisetteClientInfo          = "<MacBookPro13,3> <Mac OS X;10.12.6;16G29> <com.apple.AuthKit/1 (com.apple.akd/1.0)>"
	AnisetteUserAgent           = "akd/1.0 CFNetwork/811.5.4 Darwin/16.7.0"

	// Apple services and trust policy.
	ITunesAPIDomain              = "itunes.apple.com"
	AppleDomain                  = "apple.com"
	AppleWWWDomain               = "www.apple.com"
	WKMSPublicDomain             = "wkms-public.apple.com"
	MZStaticDomainSuffix         = ".mzstatic.com"
	AppleCDNDomainSuffix         = ".cdn-apple.com"
	PodAppStoreDomainSuffix      = "-buy.itunes.apple.com"
	ITunesSearchPath             = "/search"
	ITunesLookupPath             = "/lookup"
	PrivateInitDomain            = "init.itunes.apple.com"
	PrivateInitPath              = "/bag.xml"
	PrivateAppStoreAPIDomain     = "buy.itunes.apple.com"
	PrivateAppStoreAuthPath      = "/WebObjects/MZFinance.woa/wa/authenticate"
	PrivateAppStoreNativeDomain  = "auth.itunes.apple.com"
	PrivateAppStoreNativePath    = "/auth/v1/native"
	PrivateProvisioningURL       = "https://auth.itunes.apple.com/auth/v1/otp/1.5/finish"
	PrivatePurchasePath          = "/WebObjects/MZFinance.woa/wa/buyProduct"
	PrivateDownloadPath          = "/WebObjects/MZFinance.woa/wa/volumeStoreDownloadProduct"
	PrivatePurchaseDAAPBaseURL   = "https://pd.itunes.apple.com/WebObjects/MZPurchaseDaap.woa/purchase"
	AvailableStorefrontsURL      = "https://itunes.apple.com/WebObjects/MZStore.woa/wa/availableStoreFronts"
	StorefrontGenreURL           = "https://apps.apple.com/genre/id36"
	MachineAuthorizationPath     = "/commerce/machine/authorize"
	MachineProvisioningStartURL  = "https://gsa.apple.com/grandslam/MidService/startMachineProvisioning"
	MachineProvisioningFinishURL = "https://gsa.apple.com/grandslam/MidService/finishMachineProvisioning"
	AppleRootCertificateURL      = "https://www.apple.com/appleca/AppleIncRootCertificate.cer"

	// FairPlay and SAP protocol ABI.
	SupportedSAPVersion = uint32(200)

	FairPlayUserClientSendSelector = uint32(21)
	FairPlayUserClientSelector22   = uint32(22)
	FairPlayUserClientSelector23   = uint32(23)
	FairPlayUserClientObjectSize   = uint64(0xf0)
	FairPlayProviderVtableSize     = uint64(0x590)
	FairPlayProviderOffset         = uint64(0xd8)
	FairPlayConnectionOffset       = uint64(0xe0)
	FairPlaySendMethodOffset       = uint64(0x578)
	FairPlaySelector22Offset       = uint64(0x580)
	FairPlaySelector23Offset       = uint64(0x588)
	FairPlayMessageSize            = uint64(0x228)

	CoreFPAccountMessageMinimum = uint32(1200)
	CoreFPAccountMessageMaximum = uint32(1203)
	CoreFPVersionMessage        = uint32(1203)
	FairPlayMIGLegacyMinimum    = uint32(600)
	FairPlayMIGLegacyMaximum    = uint32(602)
	FairPlayMIGStandalone       = uint32(800)
	FairPlayMIGModernMinimum    = uint32(1100)
	FairPlayMIGModernMaximum    = uint32(1103)
	FairPlayMIGAccountMinimum   = uint32(1300)
	FairPlayMIGAccountMaximum   = uint32(1303)

	FairPlayCAModulusHex = "b2673c5d2ae78ff277cfef31bcd104fdea9fd08629900aa3ff644aef69f40ab9efc4c463ca3a2d213d528c238929aadb17dccb28c469cd7224c210c1f4781d3116c5e6ea191d2a33be80abdc1148062a1f0e6181cd799a5d12f48490c87cf6789b52f8faf1886e1072f85dcb88ecb6551497a44d0bc14f276799a6a4b3d7daad"

	// Emulator dependency release.
	UnicornVersion = "2.1.4"
)

type Artifact struct {
	Name, SHA256 string
	Size         int64
}

func MobileArtifacts() []Artifact {
	return []Artifact{
		{Name: "FairPlayIOKit", Size: 47_628_288, SHA256: "acb549c7a7ac1dc33a00f753602b73c850a69388997cdc37e531f249f769f23c"},
		{Name: "kernelcache", Size: 50_937_856, SHA256: "88569731abe6acf35b9b3a747a6e392f0e79e30827ff55586e689c15a23c9025"},
		{Name: "DeviceTree", Size: 33_928, SHA256: "03897dff6e811585371eed89a93342ccad96b9103e739039198e3ff8c9bed205"},
	}
}

func MacOSArtifacts() []Artifact {
	return []Artifact{
		{Name: "AppleMediaServices", Size: 14_813_888, SHA256: "95f4558aa2c0ccd9f96ed479e336b630b46bf4b4e0baabc1c1ac8c7d55e21ab4"},
		{Name: "commerce", Size: 2_735_088, SHA256: "c4b2088dd39aeb353f59cb57597902e8317aec66ae7da0414b03c5f932771343"},
		{Name: "adid", Size: 3_047_808, SHA256: "43419a206c28bc93ecb8884256088d18306a0a462350f83adbced8e60a94e390"},
		{Name: "CoreFP", Size: 30_764_976, SHA256: "afbc123e688a822d980d5816cc2b52f69fde669d1dca92cf85627e1cbee587f6"},
		{Name: "CoreFP.icxs", Size: 7_365_344, SHA256: "cb8f55330ec567da3e692dab5f5388bed0312dd9093340477c5759078cc2aa7b"},
		{Name: "fairplayd", Size: 17_389_744, SHA256: "1e58d37e9602dd0ca5e24b14762063b6c310248b4d3a94272771d815e4ea1784"},
		{Name: "FairPlayIOKit", Size: 2_132_320, SHA256: "47452960ec010d3a80b02cceec73a65f8a9758850fd0fb7b2fdac7a5d1b81025"},
	}
}

type CommerceSignatures struct {
	StoreGlobalClose, StoreGlobalInit, KeyBagImport, StoreKBSync string
	ADIStart, ADIEnd, ADIOTP                                     string
}

func CurrentCommerceSignatures() CommerceSignatures {
	return CommerceSignatures{
		StoreGlobalClose: "7f2303d5ffc300d1fd7b02a9fd830091a80a009008ed42f9080140f9a8831ff8e80a00900b9142b9e90a00902d4944b9",
		StoreGlobalInit:  "7f2303d5ff4301d1fd7b04a9fd030191880a00f008ed42f9080140f9a8831ff8c80a00f00b9945b9c90a00f02f4944b9",
		KeyBagImport:     "7f2303d5ff4305d1fc6f0fa9fa6710a9f85f11a9f65712a9f44f13a9fd7b14a9fd030591e21700b9e10f00f9e02700b9",
		StoreKBSync:      "7f2303d5ff0306d1fc6f12a9fa6713a9f85f14a9f65715a9f44f16a9fd7b17a9fdc30591f60305aafa0304aae32700b9",
		ADIStart:         "7f2303d5fc6fbaa9fa6701a9f85f02a9f65703a9f44f04a9fd7b05a9fd430191ff030dd1e2bf00b9e16300f9e05b00f9",
		ADIEnd:           "7f2303d5fc6fbaa9fa6701a9f85f02a9f65703a9f44f04a9fd7b05a9fd430191ff030dd1fc0304aae10f07a9e26f00b9",
		ADIOTP:           "7f2303d5fc6fbaa9fa6701a9f85f02a9f65703a9f44f04a9fd7b05a9fd430191ff0311d1e09f00f9480500d008ed42f9",
	}
}

type KextSymbols struct{ Start, Setup, Init, Message string }

func CurrentKextSymbols() KextSymbols {
	return KextSymbols{
		Start: KextStartSymbol, Setup: KextSetupSymbol,
		Init: KextInitSymbol, Message: KextMessageSymbol,
	}
}

type InstructionPattern struct{ Value, Mask uint32 }

type MobileKextPatterns struct {
	Start, Open, Decrypt, SendMessage, Selector22, Selector23, ProviderSend []InstructionPattern
}

func CurrentMobileKextPatterns() MobileKextPatterns {
	exact := ^uint32(0)
	return MobileKextPatterns{
		Start: []InstructionPattern{
			{0xd100c3ff, exact}, {0xa9014ff4, exact}, {0xa9027bfd, exact}, {0x910083fd, exact},
			{0xa9007fff, exact}, {0x910023e3, exact}, {0x52836b20, exact}, {0x52800001, exact},
			{0x52800002, exact}, {0x94000000, 0xfc000000},
		},
		Open: []InstructionPattern{
			{0xaa0203e4, exact}, {0xaa0103e0, exact}, {0x92800001, exact}, {0x92800002, exact},
			{0x52800003, exact}, {0x14000000, 0xfc000000},
		},
		Decrypt: []InstructionPattern{
			{0xd10083ff, exact}, {0xa9017bfd, exact}, {0x910043fd, exact}, {0xaa0103e0, exact},
			{0x910023e8, exact}, {0xf90007e8, exact}, {0xaa0203e1, exact}, {0xaa0303e2, exact},
			{0xaa0403e3, exact}, {0x94000000, 0xfc000000}, {0xa9417bfd, exact},
			{0x910083ff, exact}, {0xd65f03c0, exact},
		},
		SendMessage: []InstructionPattern{
			{0xd10103ff, exact}, {0xa9024ff4, exact}, {0xa9037bfd, exact}, {0x9100c3fd, exact},
			{0xaa0003e8, exact}, {0x52805840, exact}, {0x72bc0000, exact}, {0xb4000001, 0xff00001f},
			{0xaa0203f3, exact}, {0xb4000002, 0xff00001f}, {0xb9422027, exact},
		},
		Selector22: []InstructionPattern{
			{0xa9be4ff4, exact}, {0xa9017bfd, exact}, {0x910043fd, exact}, {0xaa0103f3, exact},
			{0xf9406c00, exact}, {0xf9400008, exact}, {0xf942c108, exact}, {0xd63f0100, exact},
			{0xb9000260, exact}, {0x52800000, exact},
		},
		Selector23: []InstructionPattern{
			{0xa9be4ff4, exact}, {0xa9017bfd, exact}, {0x910043fd, exact}, {0xaa0103f3, exact},
			{0xf9406c00, exact}, {0xf9400008, exact}, {0xf942c508, exact}, {0xd63f0100, exact},
			{0xb9000260, exact}, {0x52800000, exact},
		},
		ProviderSend: []InstructionPattern{
			{0xaa0703e8, exact}, {0xaa0103e0, exact}, {0xa94027e7, exact}, {0xf9400bea, exact},
			{0xa9002be9, exact}, {0xaa0203e1, exact}, {0xaa0303e2, exact}, {0xaa0403e3, exact},
			{0xaa0503e4, exact}, {0xaa0603e5, exact}, {0xaa0803e6, exact}, {0x14000000, 0xfc000000},
		},
	}
}

const (
	CoreFPExport1 = "_WIn9UJ86JKdV4dM"
	CoreFPExport2 = "_X46O5IeS"
	CoreFPExport3 = "_YlCJ3lg"
	CoreFPExport4 = "_dku592fbFAj"
	CoreFPExport5 = "_fdjkDSAFjklaf2s"
	CoreFPExport6 = "_lxpgvVMLd0S7uRl"

	AMSInitialize         = "_cp2g1b9ro"
	AMSExchange           = "_Mib5yocT"
	AMSSign               = "_Fc3vhtJDvr"
	AMSTeardown           = "_IPaI1oem5iL"
	AMSDispose            = "_jEHf8Xzsv8K"
	AMSFairPlayInitialize = "_XtCqEf5X"
	AMSFairPlayKBSync     = "_Mt76Vq80ux"
	AMSFairPlayImport     = "_ha0dkchaters6"
)

func CoreFPExports() []string {
	return []string{CoreFPExport1, CoreFPExport2, CoreFPExport3, CoreFPExport4, CoreFPExport5, CoreFPExport6}
}

func AppleMediaServicesExports(includeFairPlay bool) []string {
	exports := []string{AMSInitialize, AMSExchange, AMSSign, AMSTeardown, AMSDispose}
	if includeFairPlay {
		exports = append(exports, AMSFairPlayInitialize, AMSFairPlayKBSync, AMSFairPlayImport)
	}
	return exports
}

func CoreFPVersionReplyWords() []uint32 {
	return []uint32{0x00001200, 0x34, 0, 0x3323, 0, 1303, 0, 1, 0, 0x47, 0x11, 0, 0x2a}
}

type UnicornArtifact struct {
	URL, ArchiveSHA256, LibrarySHA256, Member, Filename, Format string
	Dependencies                                                []UnicornArtifact
}

func UnicornArtifactFor(goos, goarch string) (UnicornArtifact, bool) {
	switch goos + "/" + goarch {
	case "darwin/amd64":
		return UnicornArtifact{URL: "https://files.pythonhosted.org/packages/c8/a7/92b47771e2107a201632a199cec91e8a81ee8a071ca6b7e7d600d8c61ac9/unicorn-2.1.4-cp37-abi3-macosx_10_9_x86_64.whl", ArchiveSHA256: "2a6f738fab5fabffa56af1e7bbf16ea1e91466c342f8dc64f125bd70f36c6b80", LibrarySHA256: "51c4a6f3ce22628ecd3acd1c49b921a818ffb989ca2c473134cc7eb06094f256", Member: "unicorn/lib/libunicorn.2.dylib", Filename: "libunicorn.2.dylib"}, true
	case "darwin/arm64":
		return UnicornArtifact{URL: "https://files.pythonhosted.org/packages/6c/ae/4943c6f8524d729ec7d5e69df6407ea05d710fe77471d91cecf3fc64eb57/unicorn-2.1.4-cp37-abi3-macosx_11_0_arm64.whl", ArchiveSHA256: "d6c93e0f60328d8f4a1792af3f834137a28050fcc2305f2ec01efe8558a9844e", LibrarySHA256: "7207c8e3d7a63118fb0bca73e01816797fd51b1d8a39a4cbc7abfd562ee59c85", Member: "unicorn/lib/libunicorn.2.dylib", Filename: "libunicorn.2.dylib"}, true
	case "linux/amd64":
		return UnicornArtifact{URL: "https://files.pythonhosted.org/packages/e7/df/ded5e3684c2d7600b30cc8a7530277b8cb36644a1a9d34cade7ebb45604c/unicorn-2.1.4-cp37-abi3-manylinux_2_17_x86_64.manylinux2014_x86_64.whl", ArchiveSHA256: "9d6e6dea140560de4ebd8446661f7ef84a357d428c14a3ef09dacd306ec8c239", LibrarySHA256: "ddb196ec82b52e502c18e4a34478bf7b9f61c83c2ebaa95c74d8ded45a95da9c", Member: "unicorn/lib/libunicorn.so.2", Filename: "libunicorn.so.2"}, true
	case "linux/arm64":
		return UnicornArtifact{URL: "https://files.pythonhosted.org/packages/33/9f/32d41eb942221bcf4417cdc65537fc8b3bbbd6079d6c161e621f1dd4e94a/unicorn-2.1.4-cp37-abi3-manylinux_2_17_aarch64.manylinux2014_aarch64.whl", ArchiveSHA256: "bd1fb0c9af5f57e356d8a96928b4fe045b2e18f308ef23b481d5f970008aa722", LibrarySHA256: "a0b99458a82e268aee258205a40590411c3a9f28e42abf2942ce4e87b7d9ac65", Member: "unicorn/lib/libunicorn.so.2", Filename: "libunicorn.so.2"}, true
	case "linux-musl/amd64":
		return UnicornArtifact{URL: "https://files.pythonhosted.org/packages/ed/4b/4628ccb20eb3ad1af400de8181d1f4e5c1a3fc2affa1b3410c1b2d71af36/unicorn-2.1.4-cp37-abi3-musllinux_1_2_x86_64.whl", ArchiveSHA256: "d348a90ee90219d141cb115ef8ed7e3fd1af42afaee105f7580761d775b25e32", LibrarySHA256: "cc1a208c69b151fdd23439736b0fac9ac6e14409dae77deee900369e6daab302", Member: "unicorn/lib/libunicorn.so.2", Filename: "libunicorn.so.2"}, true
	case "linux-musl/arm64":
		return UnicornArtifact{URL: "https://files.pythonhosted.org/packages/70/38/ba5a051c844026e59ab6e0017db8cec77dbe20ab5f1d6edae1ce9d885b06/unicorn-2.1.4-cp37-abi3-musllinux_1_2_aarch64.whl", ArchiveSHA256: "01d744ba01c5cc68f1d7afe3d183f1868720fd440ec4eaedc4d1d5d9bf54b84c", LibrarySHA256: "52179305928b32c937d2d527ad6fef9d500c6fa7cdb14bf32abf7021d67271a2", Member: "unicorn/lib/libunicorn.so.2", Filename: "libunicorn.so.2"}, true
	case "windows/amd64":
		return UnicornArtifact{URL: "https://github.com/unicorn-engine/unicorn/releases/download/2.1.4/windows-mingw64-shared.7z", ArchiveSHA256: "0960f938e66fa12c448742bddd2a03aa88abeeb2b3cda7156493a2da86228d3a", LibrarySHA256: "d8f9a89222ffa74493a1d47090e17f8e1db8ac171a3128c6a76a4ea09de11469", Member: "bin/libunicorn.dll", Filename: "libunicorn.dll", Format: "7z"}, true
	case "windows/arm64":
		dependency := UnicornArtifact{URL: "https://mirror.msys2.org/mingw/clangarm64/mingw-w64-clang-aarch64-libwinpthread-14.0.0.r302.gd7f3c5201-1-any.pkg.tar.zst", ArchiveSHA256: "dd20ad17543608915a2ff9ef6f39146d5621298531e0f50706fd1e78bf1da834", LibrarySHA256: "b80722a2586c0d1de605724569a564f3c139d184deaa33b7df7415477d733467", Member: "clangarm64/bin/libwinpthread-1.dll", Filename: "libwinpthread-1.dll", Format: "tar.zst"}
		return UnicornArtifact{URL: "https://mirror.msys2.org/mingw/clangarm64/mingw-w64-clang-aarch64-unicorn-2.1.4-5-any.pkg.tar.zst", ArchiveSHA256: "e28aab2165d9cff048c29c58d6a40eb97928b23cf8ddeb78056a4b5b9805ac61", LibrarySHA256: "0ee1ebab91653645ef2b0615a8225123f7af9a49df4b6fcc5fb5d45d540ae9c2", Member: "clangarm64/bin/libunicorn.dll", Filename: "libunicorn.dll", Format: "tar.zst", Dependencies: []UnicornArtifact{dependency}}, true
	default:
		return UnicornArtifact{}, false
	}
}
