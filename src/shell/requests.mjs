// A request from the shell to a part of the page that may not be there yet. The C key, for one, asks the task board
// for its form for a new task while the board is still opening: the request waits until a receiver takes it, and
// each request is taken once, however often it was sent. A request nobody takes within REQUEST_TIMEOUT is dropped,
// so a board that opens much later (after its page failed, say) does not open the form out of the blue.

// How long a request waits for a receiver, in milliseconds. Opening a page takes well under a second.
export const REQUEST_TIMEOUT = 5000;

export function createRequests({ now = () => Date.now() } = {}) {
  // The time of the request that waits, or null.
  let sentAt = null;
  const receivers = new Set();
  function deliver() {
    for (const receiver of receivers) {
      if (sentAt === null) return;
      const fresh = now() - sentAt <= REQUEST_TIMEOUT;
      sentAt = null;
      if (fresh) receiver();
    }
  }
  return {
    send() {
      sentAt = now();
      deliver();
    },
    // Returns the function that stops receiving.
    receive(receiver) {
      receivers.add(receiver);
      deliver();
      return () => receivers.delete(receiver);
    },
  };
}

// The board opens its form for a new task (the C key, the New task button and the command).
export const newTaskRequests = createRequests();
// The shell shows the help with the keyboard shortcuts (the board's own help button).
export const shortcutHelpRequests = createRequests();
// A note of the project's memory was saved in a knowledge card (src/knowledge/KnowledgeCard.jsx, the task window and
// the element panel): App reads the notes again, so the count of Memory in the menu at the side follows at once.
export const memoryNoteSaved = createRequests();
