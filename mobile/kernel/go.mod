module netease-music-mygo/mobile/kernel

go 1.27.3

require (
	github.com/egoist/mygo v0.7.1-0.20261027023711-da3657e7f86a
	netease-music-mygo v0.0.0
	rsc.io/qr v0.2.0
)

replace (
	github.com/egoist/mygo => ./host
	netease-music-mygo => ../..
)
