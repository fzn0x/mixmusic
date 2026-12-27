// Runs `mygo build` with the arguments given, as `bun run build` does.
//
// An app built for one of the Macs' chips takes the updates of the release's
// app with it (#1805). That app is for both chips, and its updates are signed
// for darwin-universal, but mygo build has an app take updates signed for its
// own target alone: this one found each new version, downloaded it and then
// refused it. The update brings the app for both chips.
//
// MYGO_LDFLAGS, whose flags win over mygo build's own, goes to every platform
// of a build: a build for others beside Macs doesn't get the flag.
//
// Node runs it, or Bun in its place where there is none, as mygo-cli's own
// command: started as `bun`, a Bun of npm's on Windows is a batch file, which
// takes no argument with a space in it.

const args = process.argv.slice(2);

/** The platforms that args has mygo build make: those of the last -platform, or this computer's. */
function platforms() {
  let list = `${process.platform}/`;
  for (let i = 0; i < args.length && args[i] !== "--"; i++) {
    const [, value] = /^--?platform(?:=(.*))?$/s.exec(args[i]) ?? [];
    if (value !== undefined) list = value;
    else if (/^--?platform$/.test(args[i])) list = args[++i] ?? "";
  }
  return list.split(",").map((p) => p.trim()).filter(Boolean);
}

const made = platforms();
if (made.length > 0 && made.every((p) => p.startsWith("darwin/"))) {
  const target = "-X github.com/egoist/mygo.packageUpdateTarget=darwin-universal";
  process.env.MYGO_LDFLAGS = [process.env.MYGO_LDFLAGS, target].filter(Boolean).join(" ");
}

// mygo-cli's own command, with "build" before the arguments.
process.argv.splice(2, 0, "build");
await import("../../node_modules/mygo-cli/bin/mygo.js");
