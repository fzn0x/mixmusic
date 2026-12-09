// Pseudo Translator: an example of a translator of lyrics. It adds one to
// Settings › Playback › Lyrics › Translate with, which "translates" each
// line into a pseudo-language, as software tests its interface with: the
// letters carry accents and the line is wrapped in brackets, so that it
// reads as the original but is plainly not. It asks no service and needs no
// key. A translator that brings DeepL or an AI does what this one does, but
// sends the lines to it where this one changes them itself: see
// docs/plugins.md.

import type { MixMusicAPI } from "../../../sdk";

/** The accented look-alikes of the letters it changes. */
const ACCENTED: Record<string, string> = {
  a: "á", e: "é", i: "í", o: "ó", u: "ú", y: "ý", c: "ç", n: "ñ", s: "š", z: "ž",
  A: "Á", E: "É", I: "Í", O: "Ó", U: "Ú", Y: "Ý", C: "Ç", N: "Ñ", S: "Š", Z: "Ž",
};

/** pseudo is a line as the pseudo-language has it. */
function pseudo(line: string): string {
  return "[" + Array.from(line, (ch) => ACCENTED[ch] ?? ch).join("") + "]";
}

export default function activate(api: MixMusicAPI) {
  return api.lyrics.addTranslator({
    id: "pseudo",
    name: "Pseudo",
    // MixMusic gives up to 40 lines, none of them blank, and wants one
    // translation for each, in the same order. The answer may be a promise:
    // a real translator asks its service with fetch here, and throws an
    // Error that says why when the service refuses, which the lyrics panel
    // shows with the plugin's name.
    translate: (lines) => lines.map(pseudo),
  });
}
