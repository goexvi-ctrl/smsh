// swift-tools-version:5.9
import PackageDescription

// What an app for iOS needs in Swift for addfolder, pbcopy, pbpaste and open. The
// shell itself is a Go package.
let package = Package(
    name: "smsh",
    platforms: [.iOS(.v16)],
    products: [.library(name: "AddedFolders", targets: ["AddedFolders"])],
    targets: [.target(name: "AddedFolders", path: "swift")])
