# The relay protocol, v1

A relay lets a phone reach i-mux's phone server (D104) from anywhere, through a server the user
runs (D115). i-mux's computer side (`imux phone relay`, `imux __remote-serve`) and `imux-relay`
([i-mux-relay](https://github.com/hamzayogurtcuoglu/i-mux-relay)) both follow this document;
neither imports the other's code. A change that an older relay or an older i-mux would not
understand is a new version (v2), never a change to v1.

## Parts

- **The computer:** i-mux's phone server. It dials the relay and keeps the connection.
- **The relay:** forwards HTTP requests from phones to the computer of a room. It opens no message
  and knows nothing of i-mux beyond this document.
- **The phone:** a browser. It talks plain HTTPS to the relay and never knows a relay is there.
- **A room** is one computer's address on a relay: 16 random bytes in URL-safe base64 without
  padding (22 characters, `[A-Za-z0-9_-]{22}`), made by the computer when the relay is set up and
  kept with it.
- **A room key** is the computer's: 32 random bytes in URL-safe base64 without padding (43
  characters), made with its room and kept with it. Once a room was connected with a key, the
  relay takes that room only with the same key, so a computer that holds the relay's secret
  cannot take another's room (D132).
- **The secret** is the relay's: 32 random bytes in URL-safe base64 without padding (43
  characters), made on the relay's first start. Only holders of it may connect a computer. The
  relay compares it in constant time.
- **The link** is how a user hands a relay to i-mux: `https://<host>[:<port>]#<secret>`. It is
  pasted into i-mux, never opened: the secret stays in the fragment, which no browser sends.

## Paths on the relay

| Path | Who | What |
|---|---|---|
| `GET /` | anyone | a one-line page saying this is an i-mux relay |
| `GET /healthz` | anyone | `200 ok` |
| `GET /v1/check` | the computer | `204` with the right secret, `401` without it |
| `GET /v1/connect?room=R` | the computer | the computer's connection (below) |
| `/r/R` | a phone | `308` to `/r/R/` |
| `/r/R/<path>` | a phone | forwarded to the computer of room `R` as `/<path>` |

Anything else is `404`.

## The computer's connection

The computer opens a **WebSocket** (RFC 6455) to the relay, over HTTPS with HTTP/1.1 (it must
not negotiate HTTP/2 with the relay for this request), through `HTTPS_PROXY` when set. A
WebSocket, and not an `Upgrade` of i-mux's own, because CDNs and company proxies pass WebSockets
and refuse other upgrades (Cloudflare answers `400` to them, found 2026-11-28):

```
GET /v1/connect?room=R HTTP/1.1
Host: relay.example.com
Authorization: Bearer <secret>
Connection: Upgrade
Upgrade: websocket
Sec-WebSocket-Version: 13
Sec-WebSocket-Key: <16 random bytes, base64>
Sec-WebSocket-Protocol: imux-relay.v1
X-Imux-Room-Key: <room key>
User-Agent: imux/<version>
```

`X-Imux-Room-Key` came after the first relays (D132) and stays in v1: an older relay ignores it,
and an older computer does not send it. The relay keeps the SHA-256 of the first key a room is
connected with, across its restarts, and compares keys in constant time:

| The room | A connection with a key | A connection without a key |
|---|---|---|
| has no key yet | taken; the key is kept | taken, as before |
| has a key | taken when it is that key, else `409` | `409` |


The relay answers:

- `101 Switching Protocols` with `Upgrade: websocket`, the `Sec-WebSocket-Accept` of RFC 6455 and
  `Sec-WebSocket-Protocol: imux-relay.v1`: the connection is now the room's. The computer checks
  both headers.
- `400` the room or the room key is not well formed; `401` the secret is wrong; `409` the room
  has another key; `426` the request is not a WebSocket of version 13 or names no subprotocol the
  relay speaks (its answer's `Sec-WebSocket-Protocol` lists the ones it does); `429` the relay has
  as many rooms connected, or keys kept, as it allows.

After `101` the WebSocket carries a byte stream: the payloads of its **binary** messages, in
order (a text message ends the connection). The computer masks its frames and the relay does
not, as RFC 6455 says; either side answers a ping with a pong and a close with a close. Over
that stream **the relay is an HTTP/2 client and the computer an HTTP/2 server**, with prior
knowledge (no TLS inside, no `h2c` upgrade: the relay sends the HTTP/2 preface first). The
computer serves the same handler it serves on the LAN. A frame's payload is at most 1 MiB.

- One connection per room. A new one for a room that has one replaces it, once it passed the
  room key's check: the relay closes the older one (a computer that woke from sleep is the usual
  case) and logs that it did.
- The relay sends an HTTP/2 PING when nothing came from the computer for 30 s (which also keeps
  proxies from closing an idle WebSocket), and drops a connection that does not answer within
  15 s. The computer, on any loss, dials again after 1 s, doubling up to 60 s, back to 1 s after
  a connection that lasted a minute.
- A `401`, `409` or `426` stops the computer dialing; it reports it (the Phone popup, `imux phone
  relay`) until the relay is set up again. After a `409` the relay is connected again from
  scratch (`imux phone relay off`, then its link), which makes a new room and key.

## Forwarding

A request to `/r/R/<path>?<query>` goes to room `R`'s computer as `/<path>?<query>`.

- Methods: `GET`, `HEAD`, `POST`; others get `405`.
- Request bodies: at most 64 KiB (`413` otherwise), but `POST /r/R/api/upload` (a photo from
  the phone, D135): at most 17 MiB, what the computer reads for it. A relay before v0.1.2 takes
  64 KiB there too, so photos fail with `413` until it is updated.
- Request headers passed on: `Accept`, `Accept-Language`, `Content-Type`, `Content-Length`,
  `Last-Event-ID`, `User-Agent`. Every other one (cookies and `Authorization` among them) is
  dropped. The relay adds `X-Imux-Relay: v1`.
- Responses are passed on as they come, headers and all, without buffering (the event stream
  is Server-Sent Events).
- From i-mux 0.85.0 (D136) the phone's app comes from GitHub Pages and calls `/r/R/api/…` from
  that origin with requests a browser sends without a preflight (`GET`; `POST` of a
  `text/plain` body); the computer answers them with `Access-Control-Allow-Origin: *`, which the
  relay passes on like any header. It serves no page through a relay: one asked for gets `410`.
  The computer takes everything over its relay connection as the relay's, `X-Imux-Relay` or not.
  The relay changes nothing for this; it still answers `OPTIONS` with `405`. The relay adds `Strict-Transport-Security: max-age=31536000` when it
  serves TLS itself.
- No computer connected for `R` (or `R` not well formed): `503` (`404` for a malformed room)
  with a short page: "This computer is not connected to the relay."
- Limits (the relay's flags change them): 100 rooms; 1000 rooms' keys kept; 100 requests at once
  per room; per client address 20 requests a second with bursts of 40 (`429` beyond); 10 s to
  send request headers.
  Streams have no time limit while both ends are there.

## What a relay can see

Every message between a paired phone and the computer is sealed with the device's key (D104),
which only the two hold; the relay passes ciphertext. It can still see the addresses and times
of the phone and the computer, the sizes of what passes, the room, the device ids in requests,
a pairing token (valid once for two minutes, useless without the key in the QR code's
fragment, which no browser sends), and each computer's room key (it keeps only its hash). Before i-mux 0.85.0 it also passed the app's own files
(HTML, JavaScript, CSS), which it could change, and any page of its origin, a page of another
room among them, could use the keys while it was open (D132 kept them from being read out). From
0.85.0 the app comes from GitHub Pages and the computer serves no page through a relay (D136):
the relay carries sealed messages only. **Use a relay you run or trust** all the same, on a domain
of your own: whoever controls the name's DNS can get a certificate for it.

## Versions

The version is in the WebSocket subprotocol and the paths (`/v1/…`). A relay may speak several; a
computer asks for the newest it speaks and, on `426`, the newest the relay lists that it also
speaks. v1 is the only one.
