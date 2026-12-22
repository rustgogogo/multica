// Run with: node --test extensions/tapd-ai-workbench/tapd-item.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { tapdItemFromUrl, multicaLink } = createRequire(import.meta.url)("./tapd-item.js");

test("new-UI story and bug detail pages", () => {
  assert.deepEqual(tapdItemFromUrl("https://www.tapd.cn/tapd_fe/10000001/story/detail/1110000001001000123"), {
    kind: "story", id: "1110000001001000123",
  });
  assert.deepEqual(tapdItemFromUrl("https://www.tapd.cn/tapd_fe/10000001/bug/detail/1110000001001000456?x=1"), {
    kind: "bug", id: "1110000001001000456",
  });
});

test("classic UI pages and short ids", () => {
  assert.deepEqual(tapdItemFromUrl("https://www.tapd.cn/10000001/prong/stories/view/1000123"), {
    kind: "story", id: "1110000001001000123",
  });
  assert.deepEqual(tapdItemFromUrl("https://www.tapd.cn/10000001/bugtrace/bugs/view/1110000001001000456"), {
    kind: "bug", id: "1110000001001000456",
  });
});

test("side preview on a list page", () => {
  assert.deepEqual(
    tapdItemFromUrl("https://www.tapd.cn/tapd_fe/10000001/story/list?dialog_preview_id=story_1110000001001000123"),
    { kind: "story", id: "1110000001001000123" },
  );
});

test("pages that are not an item", () => {
  for (const href of [
    "https://www.tapd.cn/tapd_fe/10000001/story/list",
    "https://example.com/tapd_fe/10000001/story/detail/1",
    "not a url",
  ]) {
    assert.equal(tapdItemFromUrl(href), null);
  }
});

test("deep link", () => {
  assert.equal(multicaLink({ kind: "bug", id: "42" }), "multica://open/tapd?kind=bug&id=42");
});
