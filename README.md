<div align="center">

<h1>Scrying Pool</h1>

<p><b>Finish a Dominion Online game, press a button, see where it was won or lost.</b></p>

<p><a href="https://yourconscience.github.io/scrying-pool/"><b>See an example</b></a></p>

</div>

## Start

You need a Mac, Windows or Linux computer, a Chromium browser (Chrome, Edge, Brave, Aside) and dominion.games set to English.

1. **Get the program and open it.** It opens http://127.0.0.1:18765 in your browser. Keep it running while you play.

   On a Mac or Linux, in a terminal:

   ```bash
   curl -L https://github.com/yourconscience/scrying-pool/releases/latest/download/scrying-pool-$(uname -s)-$(uname -m).tar.gz | tar xz
   ```

   ```bash
   scrying-pool/scry
   ```

   On Windows, download [scrying-pool-Windows.zip](https://github.com/yourconscience/scrying-pool/releases/latest/download/scrying-pool-Windows.zip), unpack it and open `scry.exe`. If Windows warns that it doesn't know the program, click **More info**, then **Run anyway**.

2. **Add the extension.** Open `chrome://extensions`, turn on **Developer mode**, click **Load unpacked** and pick the `extension` folder inside `scrying-pool`. Then reload the dominion.games tab.

3. **Play.** When a game ends, press the extension's button to see how the game went, and click the game for the full review.

## What you get

<table>
<tr>
<td width="50%" valign="top">
<img src="docs/icons/clock-counter-clockwise.svg" width="36" alt=""><br>
<b>A review of every game</b><br>
How the lead moved turn by turn, what went well and badly, both final decks. League matches show all their games together.
</td>
<td width="50%" valign="top">
<img src="docs/icons/users-three.svg" width="36" alt=""><br>
<b>Turn by turn</b><br>
Step through a game and see the score, the money and where every card is.
</td>
</tr>
<tr>
<td width="50%" valign="top">
<img src="docs/icons/chart-line-up.svg" width="36" alt=""><br>
<b>What wins your games</b><br>
After 20 games: your win rate with a village, +Buy, trashing or an attack in the kingdom, by opening and by card.
</td>
<td width="50%" valign="top">
<img src="docs/icons/chats-circle.svg" width="36" alt=""><br>
<b>Notes from a match chat</b><br>
Paste the chat of a match and get one short section per game. <a href="https://yourconscience.github.io/scrying-pool/notes.html">Try it</a> without installing anything.
</td>
</tr>
</table>

## More

- [Loading games](docs/capture.md): games you played before the extension, and the Games page on your phone.
- [Scouting an opponent](docs/capture.md#scouting-an-opponent) and [comparing a league division](docs/league.md), on a Mac.
- [How it works](docs/internals.md), for developers. To build it yourself: `go install github.com/yourconscience/scrying-pool/scry@latest` with [Go](https://go.dev/dl/) 1.26 or newer.

## Good to know

- **Private.** Your games stay on your computer. Nothing is sent anywhere unless you publish your profile.
- **Finished games only.** The dominion.games Terms of Service ban tools that help during a game, so while one is on, the button shows nothing.
- **Card art** belongs to Rio Grande Games. The app downloads the images from [KingdomCreator](https://github.com/blakevanlan/KingdomCreator) when it first shows a card; none are stored here.
- **Not affiliated** with Shuffle iT, Rio Grande Games, DomBot or the Dominion League.

<sub>Code: [MIT](LICENSE). Icons: [Phosphor](https://phosphoricons.com) (MIT).</sub>
