// When a typed turn may go to the avatar.
//
// Hold typed turns (lk.chat) until the avatar finishes speaking and queued
// app events have had a chance to start their replies.
//
//   const floor = createFloor((text) => sendChat(text));
//   floor.speaking(true | false)   the avatar started or stopped speaking
//   floor.utterance()              a new avatar caption stream began
//   floor.event(ttlS)              the app is sending an event; returns a withdraw() for a failed send
//   floor.say(text)                the user typed a turn: sent now or held
//   floor.close()                  the session is over
export const QUIET_MS = 1_500;        // quiet this long = the avatar's turn is over (gaps inside a reply are under 1 s)
export const REPLY_WAIT_MS = 10_000;  // after a typed turn, how long the floor stays the avatar's if it never starts answering
const EVENT_TTL_S = 10;               // Default ttl_s for app events

export function createFloor(sendTurn) {
  let speaking = false, settled = true, closed = false, quietTimer;
  let events = [];    // deadlines of events the avatar has not started on (each dropped after its ttl)
  const held = [];    // typed turns waiting for the floor; sent together as one turn
  const eventTimers = new Set();

  const settleAfter = (ms) => {
    clearTimeout(quietTimer);
    quietTimer = setTimeout(() => { settled = true; flush(); }, ms);
  };
  const flush = async () => {
    events = events.filter((until) => until > Date.now());
    if (closed || !held.length || !settled || events.length) return;
    settled = false;             // the floor is the avatar's until it has answered,
    settleAfter(REPLY_WAIT_MS);  // or until it plainly isn't going to
    await sendTurn(held.splice(0).join('\n'));
  };

  return {
    // Returns whether this changed anything, for a speaking indicator.
    speaking(now) {
      if (now === speaking) return false;
      speaking = now;
      if (now) {
        clearTimeout(quietTimer);
        settled = false;
      } else {
        settleAfter(QUIET_MS);
      }
      return true;
    },
    // The oldest waiting event is being spoken, or will be next.
    utterance() { events.shift(); },
    event(ttlS) {
      const ttlMs = (ttlS ?? EVENT_TTL_S) * 1000;
      const until = Date.now() + ttlMs;
      events.push(until);
      const timer = setTimeout(() => { eventTimers.delete(timer); flush(); }, ttlMs + 50);
      eventTimers.add(timer);
      return () => {
        const i = events.indexOf(until);
        if (i >= 0) events.splice(i, 1);
        clearTimeout(timer);
        eventTimers.delete(timer);
        flush();
      };
    },
    say(text) {
      held.push(text);
      return flush();
    },
    close() {
      closed = true;
      clearTimeout(quietTimer);
      eventTimers.forEach(clearTimeout);
    },
  };
}
