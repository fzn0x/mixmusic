package coverwash

import _ "embed"

// Shader draws a View on the GPU, in the language of MyGo's ui/shader, From
// as image 0 and To as image 1. It is Frame's work, dithered, which a test
// holds it to. Its uniforms are the View's Time and Mix, its Look's Edge,
// Scrim and Foot, Strength, Vignette and Dither, which are WarpStrength,
// Vignette and Dither, and Grain, a number that changes the dither.
//
//go:embed wash.kage
var Shader string
