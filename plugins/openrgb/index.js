// OpenRGB lighting: lights the keyboards, mice, fans and LED strips that
// OpenRGB drives in the accent colour of the cover, beating with the bass.
// MixMusic sends nothing to OpenRGB itself: this plugin does, to OpenRGB's
// SDK server on this computer (Settings > SDK Server > Start Server, port
// 6742), through api.net, which reaches this computer only.
//
// The colour is the theme's accent, which follows the cover while Settings
// > Appearance takes the accent from the artwork. The bass is the lowest
// bins of the analyser, read about 30 times a second while a track plays.
// OpenRGB 0.7 or later, protocol version 3, which is spoken here; all
// numbers go over the wire little endian. MixMusic asks the user, the first
// time, whether this plugin may connect to port 6742; if they refuse, the
// plugin logs it once and stops trying until the plugin starts again.
const HOST = "localhost";
const PORT = 6742;
// How often the lights are set, in milliseconds: about 30 times a second.
const FRAME = 33;
// The protocol version this plugin speaks.
const PROTOCOL = 3;
// The dimmest the lights get between beats, from 0 to 1.
const FLOOR = 0.25;
// Packet IDs of OpenRGB's SDK.
const COUNT = 0;
const DATA = 1;
const PROTOCOL_VERSION = 40;
const CLIENT_NAME = 50;
const UPDATE_LEDS = 1050;
const SET_CUSTOM_MODE = 1100;
/** The bytes of a text of letters and digits, which is all this plugin sends. */
function ascii(text) {
    const out = new Uint8Array(text.length);
    for (let i = 0; i < text.length; i++)
        out[i] = text.charCodeAt(i);
    return out;
}
/** A packet: the 16 byte header, "ORGB", the device, the packet ID and the payload's size, then the payload. */
function packet(device, id, payload = new Uint8Array(0)) {
    const out = new Uint8Array(16 + payload.length);
    const view = new DataView(out.buffer);
    out.set(ascii("ORGB"), 0);
    view.setUint32(4, device, true);
    view.setUint32(8, id, true);
    view.setUint32(12, payload.length, true);
    out.set(payload, 16);
    return out;
}
function u32(n) {
    const out = new Uint8Array(4);
    new DataView(out.buffer).setUint32(0, n, true);
    return out;
}
/** The payload that sets every LED of a device to one colour: its size, the number of colours, then R, G, B and a pad byte each. */
function colours(leds, r, g, b) {
    const out = new Uint8Array(6 + leds * 4);
    const view = new DataView(out.buffer);
    view.setUint32(0, out.length, true);
    view.setUint16(4, leds, true);
    for (let i = 0; i < leds; i++)
        out.set([r, g, b, 0], 6 + i * 4);
    return out;
}
/** Reads the fields of a device's data in order. */
class Reader {
    bytes;
    at = 0;
    view;
    constructor(bytes) {
        this.bytes = bytes;
        this.view = new DataView(bytes.buffer, bytes.byteOffset, bytes.length);
    }
    skip(n) {
        this.at += n;
    }
    u16() {
        const v = this.view.getUint16(this.at, true);
        this.at += 2;
        return v;
    }
    u32() {
        const v = this.view.getUint32(this.at, true);
        this.at += 4;
        return v;
    }
    /** Skips a string: its length, which counts its closing zero, then its characters. */
    skipString() {
        this.skip(this.u16());
    }
}
/** How many LEDs a device has, from its data as protocol version `version` sends it. */
function ledCount(data, version) {
    const r = new Reader(data);
    r.skip(4); // the data's size
    r.skip(4); // the type
    r.skipString(); // the name
    if (version >= 1)
        r.skipString(); // the vendor
    r.skipString(); // the description
    r.skipString(); // the version
    r.skipString(); // the serial
    r.skipString(); // the location
    const modes = r.u16();
    r.skip(4); // the active mode
    for (let i = 0; i < modes; i++) {
        r.skipString(); // the mode's name
        r.skip(4); // its value
        r.skip(4); // its flags
        r.skip(8); // speed min and max
        if (version >= 3)
            r.skip(8); // brightness min and max
        r.skip(8); // colours min and max
        r.skip(4); // its speed
        if (version >= 3)
            r.skip(4); // its brightness
        r.skip(8); // direction and colour mode
        r.skip(r.u16() * 4); // its colours
    }
    const zones = r.u16();
    for (let i = 0; i < zones; i++) {
        r.skipString(); // the zone's name
        r.skip(4 + 12); // its type, and the LEDs it takes at least, at most and has
        const matrix = r.u16();
        r.skip(matrix); // its matrix, which `matrix` bytes hold
    }
    return r.u16();
}
/** The colour of a CSS hex, as a number each of red, green and blue. */
function rgb(hex) {
    const m = /^#?([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})/i.exec(hex);
    return m ? [parseInt(m[1], 16), parseInt(m[2], 16), parseInt(m[3], 16)] : [255, 255, 255];
}
export default function activate(api) {
    let socket;
    // The LEDs of each device, by its index.
    let devices = [];
    let busy = false;
    let retryAt = 0;
    // The brightness now, from 0 to 1: it jumps up with the bass and falls back.
    let level = FLOOR;
    let colour = rgb(api.ui.theme().accent);
    let colourAt = 0;
    let stopped = false;
    const bins = new Uint8Array(api.player.analyser().frequencyBinCount);
    /** Reads packets until one of `id` arrives, as OpenRGB may tell of other things in between, and gives its payload. */
    async function reply(s, id) {
        for (;;) {
            const head = await s.read(16);
            const view = new DataView(head.buffer, head.byteOffset, 16);
            const payload = view.getUint32(12, true) > 0 ? await s.read(view.getUint32(12, true)) : new Uint8Array(0);
            if (view.getUint32(8, true) === id)
                return payload;
        }
    }
    async function connect() {
        const s = await api.net.connect(HOST, PORT);
        try {
            await s.write(packet(0, CLIENT_NAME, ascii("MixMusic\0")));
            await s.write(packet(0, PROTOCOL_VERSION, u32(PROTOCOL)));
            const server = new DataView((await reply(s, PROTOCOL_VERSION)).buffer).getUint32(0, true);
            const version = Math.min(PROTOCOL, server);
            await s.write(packet(0, COUNT));
            const count = new DataView((await reply(s, COUNT)).buffer).getUint32(0, true);
            const found = [];
            for (let i = 0; i < count; i++) {
                await s.write(packet(i, DATA, u32(version)));
                found[i] = ledCount(await reply(s, DATA), version);
                // Custom mode: the device takes the colours sent, not those of an effect of its own.
                await s.write(packet(i, SET_CUSTOM_MODE));
            }
            devices = found;
            console.log(`openrgb: lighting ${count} devices`);
        }
        catch (e) {
            s.close();
            throw e;
        }
        return s;
    }
    async function frame() {
        if (busy || stopped)
            return;
        busy = true;
        try {
            if (!socket) {
                if (Date.now() < retryAt)
                    return;
                try {
                    socket = await connect();
                }
                catch (e) {
                    if (String(e?.message).startsWith("not allowed")) {
                        // The user refused the connection: say so once, and stop. Settings > Plugins takes the answer back.
                        console.log(`openrgb: not allowed to connect to port ${PORT}: ${e.message}`);
                        stopped = true;
                        clearInterval(timer);
                        return;
                    }
                    // OpenRGB is not running, or its server is not started: ask again in 5 seconds.
                    retryAt = Date.now() + 5000;
                    return;
                }
            }
            if (Date.now() - colourAt > 500) {
                colour = rgb(api.ui.theme().accent);
                colourAt = Date.now();
            }
            let bass = 0;
            if (api.player.state().playing) {
                api.player.analyser().getByteFrequencyData(bins);
                // The lowest three bins, up to about 500 Hz, where the kick and the bass are.
                bass = (bins[0] + bins[1] + bins[2]) / (3 * 255);
            }
            // Up at once with a beat, back down a tenth of the way each frame.
            const target = FLOOR + (1 - FLOOR) * bass;
            level = target > level ? target : level + (target - level) * 0.1;
            const [r, g, b] = colour.map((c) => Math.round(c * level));
            const parts = [];
            devices.forEach((leds, i) => {
                if (leds > 0)
                    parts.push(packet(i, UPDATE_LEDS, colours(leds, r, g, b)));
            });
            const all = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
            let at = 0;
            for (const p of parts) {
                all.set(p, at);
                at += p.length;
            }
            await socket.write(all);
        }
        catch (e) {
            // The connection is gone, as OpenRGB quit: connect again.
            socket?.close();
            socket = undefined;
            retryAt = Date.now() + 5000;
        }
        finally {
            busy = false;
        }
    }
    const timer = setInterval(frame, FRAME);
    return () => {
        stopped = true;
        clearInterval(timer);
        socket?.close();
    };
}
