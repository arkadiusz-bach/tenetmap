import React from 'react';

// Shows a translated sentence with elements in its {placeholders}, e.g. code or a link inside the text:
//   <Trans text={translatedSentence} values={{ file: <code>config.toml</code> }} />
// The translation leaves placeholders without a value as they are, so the elements go in here, wherever the
// translation puts them.
export default function Trans({ text, values = {} }) {
  return text.split(/(\{\w+\})/).map((part, index) => {
    const name = /^\{(\w+)\}$/.exec(part)?.[1];
    return <React.Fragment key={index}>{name && name in values ? values[name] : part}</React.Fragment>;
  });
}
