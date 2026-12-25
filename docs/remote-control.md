# Remote control
<!-- docs: group=using order=75 -->

With MixMusic on two computers of the same network, as a desktop and a
laptop, one can show what the other plays and control it: play, pause,
next, previous, seeking, the volume, shuffle, repeat, mute, like, where
it plays and the queue. It can also move what plays on it to the other,
and what plays on the other to it. There is no server and no account: the two
find each other on the network and talk directly.

## Turn it on

On the computer you want to control, open Settings › Desktop › Remote
control and turn on **Allow remote control**. It is off at first. The
other computers with MixMusic on the same network then find this one,
by its name, which the setting tells.

Turned off, no other computer finds it or controls it, those paired
included, until you turn it on again.

While it's on, the setting also lists the computer's **Address for a
phone**: its address on each of its networks with the port remote control
listens on, as `192.168.1.20:52341`. The port stays the same from start to
start, so an address typed once keeps working.

## Pair once

On the computer you control from:

1. Click the [cast button](casting.md) in the player bar. Below the cast
   devices, its menu lists the computers with remote control on, as
   "Desktop · MixMusic".
2. Choose one. Its page opens and asks to pair: click **Pair**.
3. The other computer shows a code of 6 digits, with this computer's name.
   Type the code on this one, and **Pair**.

The code works once, for 2 minutes. If you didn't ask for it, **Cancel**
on the computer that shows it refuses the pairing. A code typed wrong
fails the pairing on both computers: click **Pair** again for a new one.

Both computers end a pairing the same way. When the one you control can't
keep it, as when its disk is full or takes longer than 30 seconds, or this
one stops answering before it hears that it went, neither keeps the
other, and the one you control says the pairing didn't finish. Click
**Pair** again.

The two computers remember each other from then on, and pair no more.

### From a phone or a tablet

MixMusic on a phone or a tablet controls MixMusic on a computer; nothing
controls the phone. On a phone, open the **More** tab, then **Remote
control**; on a tablet or a TV, which have the sidebar, open **Remote
control** there. It lists
the computers with remote control on that it finds on the same network.
Choose one to pair with it as above.

While the page shows, it looks again every few seconds, so a computer that
turns remote control on, or one a look missed, shows without the page
being opened again.

On an iPhone or an iPad, iOS asks first whether MixMusic may find devices
on your local network: allow it, or the phone finds no computer. You can
allow it later in the iPhone's Settings › Privacy & Security › Local
Network.

A phone that finds none, as on a network that drops the multicast
computers are found by, adds one by hand: type one of the computer's **Address for a phone** under **Add
one by its address**, and **add**. Its page opens, to pair. The phone
remembers that address, and connects there from then on.

On Android, MixMusic holds Wi-Fi's multicast lock while it looks for the
computers, which many phones need to hear them, and lets it go after.

A phone paired signs in to YouTube Music with the computer's sign-in, as
[Accounts](accounts.md#on-a-phone-or-a-tablet) says: the computer asks you
first, in a dialog that names the phone, and hands it over only once you
**Allow** it there. **Don't allow**, closing the dialog, or two minutes
without an answer, refuses it.

## Control it

The page of a computer paired shows what plays there: the cover, the
title, the artists and the album, with **Like**, which likes the track
there, as its own window does, where the heart shows it liked, and the
next 40 tracks. Under them:

- **Shuffle**, **Previous**, **Play** or **Pause**, **Next** and
  **Repeat** (off, all, one), with **Jump to the highlight** when the
  track that plays there has one: shuffle and repeat show as they are
  there;
- the seek bar, which seeks once you let go of it, and marks the parts
  that computer [skips](playing-music.md#skipping-parts-of-videos) as its
  own seek bar does, with their kinds and times under the pointer: a
  computer with an older MixMusic tells none;
- **Mute** and the volume of that computer;
- **Output device**, which picks where that computer plays: its system's
  default, one of its sound outputs, as its
  [output device](playing-music.md#the-output-device) setting chooses
  it, or a [cast device](casting.md) it found. Choosing one of its sound
  outputs brings back what it casts.

Its queue, under **Next on …**, works as this computer's does: click a
track's cover, or double-click the track, to play it there; drag a track
onto another to move it to that one's place; the cross beside a track, or
**Remove from the queue** in its menu, takes it out; and **Clear** empties
the queue there after the track that plays.

What you do there, on its own window, its keys or its media controls,
shows here too. The page connects again by itself when the other computer
was asleep or left the network a moment.

## Move what plays there here

While something plays on the other computer, its page shows **move here**
beside the track. That moves what plays there to this computer: the
queue, the track that plays and where it is, whether it plays, shuffle
and repeat. This computer plays it in place of what it played, and the
other pauses, once this one took at least one track, and says so. It
keeps the bounds of **Move to …** below: up to 100 tracks before the one
that plays and 1,000 in all.

The tracks play here as those moved there play there: YouTube Music and
Spotify tracks as this computer plays theirs, and the other computer's
music files as this one's own files of the same songs, matched the same
way. This computer says how many it left out. When it has none of the
tracks, nothing moves, and the music plays on there.

Only a computer paired to control the other can move what plays there.

## Move what plays here there

While something plays on this computer, the page of the other shows it,
under **On this computer**, with **Move to …**. That moves it there: the
queue, the track that plays and where it is, whether it plays, shuffle
and repeat. The other computer plays it in place of what it played, and
this one pauses. The queue moves with up to 100 tracks before the one that
plays and the rest after it, 1,000 tracks at most.

Each track plays there as if it had been chosen there:

- **YouTube Music and Spotify** tracks play as that computer plays
  theirs: a Spotify track as its Spotify settings say, or from YouTube
  Music when it isn't signed in to Spotify. A track that needs a sign-in
  that computer hasn't fails there, as it would if chosen there.
- **Music files of this computer** don't move: their paths name nothing
  on the other computer. It plays its own file of the same song instead:
  one whose tags have the same title and an artist of the same name, of
  the same length give or take 3 seconds, of the same album first. A file
  it doesn't have is left out of the queue there, and this computer says
  how many were. When the track that plays here is one, the next track
  plays there, from its start. When it has none of the tracks, nothing
  moves, and the music plays on here. A file is never looked for on
  YouTube Music or Spotify.

## Paired computers

Settings › Desktop › Remote control lists the computers paired, with what
each does: one that **can control this computer**, or one **you control
from here**. **Remove** forgets it. A computer removed while it controls
this one stops at once, and its page says so: it has to pair again.

## From a phone's browser

A phone on the same network can control this computer from its web
browser, with nothing to install: play and pause, previous and next,
seeking, the volume and mute, shuffle and repeat, the next 40 tracks of
the queue, which it plays, moves, removes or clears, and a search that
plays a song, an album, an artist's songs or a playlist now, next or last.
It shows the cover, the title, the artists, the album, where the track is,
and whether it's connected, in the colors and the language of MixMusic
here.

1. In **Settings › Desktop › Remote control**, turn on **Control from a
   phone**. It's off at first.
2. Scan the QR code it shows with the phone's camera, and open the page.
   Or type the address under it, as `http://192.168.1.20:8285`, in the
   phone's browser.
3. Give the phone a name, then **pair**:
   - Opened by the QR code, the phone asks here: **A phone asks to control
     this computer**. **Allow** lets it, **Don't allow** refuses it. The
     QR code works once, for 2 minutes, then MixMusic shows another.
   - Opened by the address, **get a code**: MixMusic shows a code of 6
     digits here, as it does for a computer, which you type on the phone.
     It works once, for 2 minutes.

The phone stays paired while you use it: after 30 minutes unused, and each
time MixMusic starts, it pairs again. With **Keep phones paired** on, it
stays paired until you remove it. The phones paired are listed under the
switch, each with **Remove**, which cuts it off at once; turning **Control
from a phone** off cuts them all off.

With a screen reader, each button of the queue is named by its track, as
"Move Late Nights up", and your place in the queue stays as the music plays
on. A track you move says its new place, and the seek slider says where the
song is, as "1:20 of 3:45".

**Network for phones** picks which of the computer's networks the page
listens on, when it has several: Wi-Fi and Ethernet come first, virtual
machines' and VPNs' networks after. **Port for phones** is 8285 at first,
and can be any from 1024 to 65535: it stays from start to start, so a
bookmark on the phone and a firewall rule keep working. When the computer
has no private network address, or another program has the port, the
setting says so in place of the QR code.

### What it promises, and what it doesn't

The page is plain HTTP, as phones' browsers open a page on the network
without a warning, so what it sends isn't encrypted. Someone else on the
same Wi-Fi could read what plays, and a phone's access key, and use that
key to control this computer until you remove that phone. Turn it on at
home or on a network you trust, not on a café's or a hotel's.

Within that, MixMusic keeps the rest out:

- A phone pairs only as you allow it here, or by the code shown here.
- Each phone gets a key of its own, sent only in a header, never in an
  address. MixMusic keeps only a fingerprint of it, from which the key
  can't be read back.
- The page listens on one address of your local network only, never on
  the internet's side of your router.
- Another website's page can't send it commands, nor reach it under
  another name, and the page loads nothing but its own files.
- Each phone gets 10 commands at once, then one each fifth of a second,
  and a command sent twice runs once.

## Safe on a shared network

What the two send is encrypted, and only they can read it. Each MixMusic
has a key of its own, which your system's credential store keeps, and the
code proves, as you pair, that each talks to the other and not to someone
else on the network: from then on, each knows the other by its key. A
computer that only takes the other's name, or its address, is refused.
Someone who tries codes has one chance in a million each time, and each
code is good for one try. [How it works inside](architecture/remote.md)
tells more.

## Firewalls and the local network

While remote control is on, or a room of
[Listen with friends](listen-with-friends.md) is open, MixMusic listens
for the other computers on your local network. So the first time you turn
it on, your system may ask about it:

- **Windows**: Windows Defender Firewall asks whether MixMusic may take
  connections from your network. Allow it on private networks, such as the
  one at home. MixMusic's **Settings › Desktop › Windows Firewall** then
  tells whether the other computers on your network can reach it, and why
  not when they can't:
  - **Cancel**, or closing the question, makes Windows block MixMusic.
    **Allow** there lets MixMusic in on private networks, with one approval
    from Windows: an administrator's, which asks for their password when
    you aren't one.
  - **A public network** keeps MixMusic out. If you trust it, as the one at
    home, make it private: **network settings** opens the page of Windows'
    settings that does.
  - **"Block all incoming connections"**, in Windows Security, and a
    firewall your organization runs keep MixMusic out whatever its rules
    say: turn the first off, or ask the second's administrators.

  While remote control is on, its group says so too when the firewall
  keeps the other computers out.
- **macOS**: macOS asks whether MixMusic may find and connect to devices
  on your local network. Allow it on both computers; System Settings ›
  Privacy & Security › Local Network changes it later. Once you allow it,
  the other computers find this one within a minute, without a restart.
  With the macOS firewall on, allow MixMusic's incoming connections too.
- **Linux**: a firewall such as ufw or firewalld must let in the port
  MixMusic picks, which changes each start, and mDNS's, UDP 5353: allow
  incoming connections from your local network, as
  `sudo ufw allow from 192.168.1.0/24` does for the addresses 192.168.1.x.

For a phone's browser, the firewall must let in the port of **Port for
phones**, 8285 at first, from your local network: on Linux, as
`sudo ufw allow from 192.168.1.0/24 to any port 8285 proto tcp` or
`sudo firewall-cmd --add-port=8285/tcp --permanent` then
`sudo firewall-cmd --reload`. On Windows and macOS, allowing MixMusic
covers it.

## When it doesn't work

- **The computer isn't in the menu.** Remote control must be on there,
  MixMusic running, and both computers on the same network: a guest
  network, or a router that keeps its devices apart, hides them from each
  other, and some networks don't pass the messages computers are found by
  (mDNS) between Wi-Fi and wired ones.
- **"Couldn't reach …"**: the computer may be asleep, or its firewall may
  turn MixMusic away (see above).
- **"That isn't the code … showed"**: click **Pair** again, for a new code.
- **"… couldn't keep the pairing"**: MixMusic there couldn't keep this
  computer among those paired, and tells why there, as a disk that is
  full or too slow. Pair again.
- **"… removed this computer"**: it was removed there. Pair again.
- **"Another computer answered in place of …"**: something else on the
  network answers at the address of the computer paired. MixMusic doesn't
  talk to it.
- **"MixMusic on … is older"**: update MixMusic there. Until then its page
  here shows what plays there and controls it, but doesn't change what
  that MixMusic doesn't take yet: its queue, moving what plays here to
  it or what plays there here, shuffle, repeat, mute, like or its output
  device. Its page shows the next 20 tracks.

- **The phone's page doesn't load.** The phone must be on the same
  network as the computer, not on mobile data or a guest network, and the
  firewall must let in the port (see above). If the computer has several
  networks, pick the one the phone is on in **Network for phones**.
- **"That ran out"**: scan the QR code again, or get another code.
- **"This phone is no longer paired"**: it was removed, went 30 minutes
  unused, or MixMusic started again. Pair it again, or turn on **Keep
  phones paired**.

## Not yet

Seeing more than the other computer's next 40 tracks. The phone's page
shows no lyrics yet.
