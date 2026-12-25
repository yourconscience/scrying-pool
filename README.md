<div align="center">

<h1>Scrying Pool</h1>

<p><b>Finish a Dominion Online game, press a button, see where it was won or lost.</b></p>

<p><a href="https://yourconscience.github.io/scrying-pool/"><b>See an example</b></a></p>

</div>

## Start

You need a computer with Chrome, Edge, Brave, Aside or another Chromium browser, and dominion.games set to English.

1. **Download** [scrying-pool.zip](https://github.com/yourconscience/scrying-pool/releases/latest/download/scrying-pool.zip) and unpack it. Keep the folder: the browser runs the extension from it.

2. **Add it to the browser.** Open `chrome://extensions`, turn on **Developer mode**, click **Load unpacked** and pick the folder. Then reload the dominion.games tab.

3. **Play.** When a game ends, press the Scrying Pool button in the browser's toolbar to see how it went, and click the game for the full review. **Missing a game?** on that page loads the ones you played before.

To update, put the new files into the same folder and press the reload arrow on the extension's card in `chrome://extensions`. Your games stay.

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

- [Saving and loading games](docs/capture.md): what the extension does on dominion.games, and backups.
- [How it works](docs/internals.md), for developers, and the `scry` command: the same pages on your phone, loading games every morning, [comparing a league division](docs/league.md).

## Good to know

- **Private.** Your games stay in your browser. Save them to a file from the Games page now and then: removing the extension deletes them.
- **Finished games only.** The dominion.games Terms of Service ban tools that help during a game, so while one is on, the button shows nothing.
- **Card art** belongs to Rio Grande Games. The app downloads the images from [KingdomCreator](https://github.com/blakevanlan/KingdomCreator) when it first shows a card; none are stored here.
- **Not affiliated** with Shuffle iT, Rio Grande Games, DomBot or the Dominion League.

<sub>Code: [MIT](LICENSE). Icons: [Phosphor](https://phosphoricons.com) (MIT).</sub>
