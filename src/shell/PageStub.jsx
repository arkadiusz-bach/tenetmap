import React from 'react';
import { EmptyState } from './Page.jsx';

// <PageStub title text />: a page that is not built yet: its heading and one sentence saying what will be here.
export default function PageStub({ title, text }) {
  return <EmptyState title={title} text={text} />;
}
