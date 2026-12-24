// Build tools, kept out of the app's module so the app gains no dependencies.
module github.com/Perlsowisdom/glossa/tools

go 1.27.0

require (
	github.com/srwiley/oksvg v0.1.0
	github.com/srwiley/rasterx v0.0.0-20261128054241-78f2104be592
	github.com/tc-hib/winres v0.3.1
)

require (
	github.com/nfnt/resize v0.0.0-20180221191011-83c6a9932646 // indirect
	golang.org/x/image v0.12.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)
