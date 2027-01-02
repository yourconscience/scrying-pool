# How to analyse a game

Back to the [README](../README.md). For an agent (or a person) asked what a player did well or badly in a game. The [match review](match-review.md) states facts; this is how to judge a decision on top of them.

## The rule

Judge a move by what the player could know when they made it, against the opponent's best reply. The reply in the log is one of many: it tells you what happened, not whether the move was right.

## Steps

1. **Read the whole game once** to find the turns that mattered: `scry review game.log`, then the log itself for those turns.
2. **Go back to the decision.** `scry review -until PLAYER:N game.log` stops after that player's turn N. It gives the decks and the score then, who a tie would go to, and how many gains are left until three piles are empty. Don't use anything that came later. To see the position the player started from, stop after the opponent's turn before it.
3. **Say what the move was for** before looking for a better one. Ask what each card gained or left in the Supply allows or prevents, for both players. A move that looks slow is often insurance. When you can't see the reason, ask the player, and don't call it a mistake.
4. **Play the alternative through.** Check that the actions, buys and $ are there, and that a card gained in the middle of the turn wasn't needed later in it.
5. **Look for the reply that punishes it.** Give the opponent a good hand from the deck they have. Can they end the game ahead or level? Count their points (Provinces, Duchies, Curses they hand out), the gains they can make on top of the buy, and the tie. Do the same for the move that was played.
6. **Compare both moves against the same replies.** An alternative that wins more often but opens an immediate loss is a trade-off: give both sides of it.

## What to call it

| Call it | When |
|---|---|
| A mistake | The alternative is at least as good against every reply you can find, using only what the player knew |
| A trade-off | Each move is better against some replies. Say which, and how likely if you counted it |
| Luck | The move was fine and the draw, or the reply, decided it |
| Don't know | You couldn't check it. Say what is missing |

## Numbers

- With a percentage, say what it assumes: whose hand is random, what each player does with it, and what is held fixed. "Wins 100%" when the opponent's reply is copied from the log says nothing about the decision.
- The opponent's hidden cards are drawn from their deck minus the cards seen in play, in the discard pile or on a mat.
- A simple playing rule in a simulation makes both players weaker than they are. Say so.

## Cards and wording

- Check a card's text and its cost in this game, with any reducers, before using it in an argument.
- One game gives facts about that game. Don't turn it into a general rule.
- Lead with the turns that decided the game, and say when the player's choice was right.

## Example: game 187874325

After gamrevinu's turn 17 the score was 28-24. Estates were gone, 1 Curse and 2 Mapmakers were left. During the turn gamrevinu had gained an Oasis with Ironworks where a Mapmaker was possible.

- **The wrong analysis:** take the Mapmaker, and the game can be closed next turn. In the log the opponent had $4, so "nothing could go wrong".
- **What it missed:** with 1 Curse and 1 Mapmaker left, the opponent's Young Witch and Ironworks empty both piles, and a Province on top wins the game 30-27 at once. With 2 Mapmakers, one Ironworks isn't enough. The opponent's deck held all of these cards.
- **Counted:** 200,000 random hands from the opponent's deck, played by a simple rule. They have the Province, the Young Witch and the Ironworks together in about 8%, and a Duchy in place of the Province, which ends it 27-27 as a shared win, in about 29%. With 2 Mapmakers left they can't end the game either way.
- **The verdict:** a trade-off, and the Oasis was insurance. Not a mistake.
