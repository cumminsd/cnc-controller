import test from 'node:test';
import assert from 'node:assert/strict';
import { escapeHTML, countLines, formatDuration } from './api.ts';

test('escapeHTML escapes all dangerous HTML characters', () => {
  assert.equal(escapeHTML('<script>alert("x" & \'y\')</script>'), '&lt;script&gt;alert(&quot;x&quot; &amp; &#39;y&#39;)&lt;/script&gt;');
  assert.equal(escapeHTML(null), '');
  assert.equal(escapeHTML(42), '42');
});

test('countLines counts lines accurately without splitting', () => {
  assert.equal(countLines(''), 0);
  assert.equal(countLines('G0 X0'), 1);
  assert.equal(countLines('G0 X0\nG1 X10\nM30'), 3);
  assert.equal(countLines('a\n'), 2);
});

test('formatDuration formats seconds, minutes, and hours with zero padding', () => {
  assert.equal(formatDuration(0), '0.0s');
  assert.equal(formatDuration(42.34), '42.3s');
  assert.equal(formatDuration(65), '1m 05s');
  assert.equal(formatDuration(3665), '1h 01m 05s');
});
