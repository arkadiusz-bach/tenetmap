// The logic of the app's confirmation (src/shell/ConfirmDialog.jsx), kept apart from React so it can be tested.
//
// createConfirm(onChange) asks one question at a time: ask(question) shows it (onChange({id, question})) and returns
// a promise; answer(value) settles it, true only for a confirmation (true itself), and hides it (onChange(null)).
// A question nobody answers is a no: a new question answers the open one with false, and so does the component
// that asked when it goes away (it calls answer(false)), so no caller waits forever. id grows with every question,
// so each one is a dialog of its own.
export function createConfirm(onChange) {
  let pending = null;
  let asked = 0;
  function answer(value) {
    if (!pending) return;
    const { resolve } = pending;
    pending = null;
    onChange(null);
    resolve(value === true);
  }
  function ask(question) {
    answer(false);
    return new Promise((resolve) => {
      asked += 1;
      pending = { resolve };
      onChange({ id: asked, question });
    });
  }
  return { ask, answer };
}

// The button a question starts on: Cancel for a danger question (deleting, removing, signing out), so a stray Enter
// changes nothing; the confirm button otherwise.
export function firstFocus(question) {
  return question?.danger ? 'cancel' : 'confirm';
}
