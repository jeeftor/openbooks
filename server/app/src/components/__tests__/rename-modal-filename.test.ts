// @vitest-environment jsdom
import { describe, it, expect, beforeEach } from "vitest";
import { mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { nextTick } from "vue";

import RenameModal from "../RenameModal.vue";
import StagedRenameModal from "../StagedRenameModal.vue";
import { useAppStore } from "../../stores/app";
import { MessageType, NotificationType } from "../../types/messages";

function inputValue(input: { element: Element }): string {
  return (input.element as HTMLInputElement).value;
}

function findButton(wrapper: VueWrapper, text: string) {
  return wrapper.findAll("button").find((button) => button.text().includes(text));
}

describe("rename modal filename stability", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it("does not rewrite the live-rename file field while the title is being typed", async () => {
    const store = useAppStore();
    const wrapper = mount(RenameModal);

    store.pendingRename = {
      type: MessageType.RENAME_PROMPT,
      appearance: NotificationType.NOTIFY,
      title: "test",
      ircFilename: "Brian Staveley - The Last Mortal Bond.epub",
      metadata: undefined,
      options: [{ id: "keep", label: "Keep IRC filename", preview: "Brian Staveley - The Last Mortal Bond.epub", isOrganized: false }],
      replaceSpace: "",
    };
    await nextTick();

    const titleInput = wrapper.get('input[placeholder="Unknown title"]');
    const fileInput = wrapper.get('input[placeholder="book.epub"]');
    expect(inputValue(fileInput)).toBe("Brian Staveley - The Last Mortal Bond.epub");

    await titleInput.setValue("The Last Mortal Bond");
    expect(inputValue(fileInput)).toBe("Brian Staveley - The Last Mortal Bond.epub");
  });

  it("only derives the filename from the title when the user explicitly chooses it", async () => {
    const store = useAppStore();
    const wrapper = mount(RenameModal);

    store.pendingRename = {
      type: MessageType.RENAME_PROMPT,
      appearance: NotificationType.NOTIFY,
      title: "test",
      ircFilename: "Brian Staveley - The Last Mortal Bond.epub",
      metadata: undefined,
      options: [{ id: "keep", label: "Keep IRC filename", preview: "Brian Staveley - The Last Mortal Bond.epub", isOrganized: false }],
      replaceSpace: "",
    };
    await nextTick();

    const titleInput = wrapper.get('input[placeholder="Unknown title"]');
    const fileInput = wrapper.get('input[placeholder="book.epub"]');
    await titleInput.setValue("The Last Mortal Bond");

    const useTitle = findButton(wrapper, "Use title as filename");
    expect(useTitle).toBeDefined();
    await useTitle!.trigger("click");
    expect(inputValue(fileInput)).toBe("The Last Mortal Bond.epub");

    const useOriginal = findButton(wrapper, "Use original filename");
    expect(useOriginal).toBeDefined();
    await useOriginal!.trigger("click");
    expect(inputValue(fileInput)).toBe("Brian Staveley - The Last Mortal Bond.epub");
  });

  it("applies a filename author-first quick fill without touching the file field", async () => {
    const store = useAppStore();
    const wrapper = mount(StagedRenameModal);

    store.pendingStagedBook = {
      type: MessageType.STAGED_BOOK_RESUME,
      appearance: NotificationType.NOTIFY,
      title: "test",
      stagedId: "staged-1",
      ircFilename: "Brian Staveley - The Last Mortal Bond.epub",
      metadata: undefined,
      options: [{ id: "keep", label: "Keep IRC filename", preview: "Brian Staveley - The Last Mortal Bond.epub", isOrganized: false }],
      replaceSpace: "",
      stagedAt: "2026-12-20T00:00:00Z",
      queuePosition: 1,
      totalQueued: 1,
    };
    await nextTick();

    expect(wrapper.text()).toContain("Quick fill from filename");
    const quickFill = findButton(wrapper, "Use as Author — Title");
    expect(quickFill).toBeDefined();
    await quickFill!.trigger("click");

    expect(inputValue(wrapper.get('input[placeholder="Unknown author"]'))).toBe("Brian Staveley");
    expect(inputValue(wrapper.get('input[placeholder="Unknown title"]'))).toBe("The Last Mortal Bond");
    expect(inputValue(wrapper.get('input[placeholder="book.epub"]'))).toBe("Brian Staveley - The Last Mortal Bond.epub");
  });

  it("does not rewrite the staged-book file field while the title is being typed", async () => {
    const store = useAppStore();
    const wrapper = mount(StagedRenameModal);

    store.pendingStagedBook = {
      type: MessageType.STAGED_BOOK_RESUME,
      appearance: NotificationType.NOTIFY,
      title: "test",
      stagedId: "staged-1",
      ircFilename: "Brian Staveley - The Last Mortal Bond.epub",
      metadata: undefined,
      options: [{ id: "keep", label: "Keep IRC filename", preview: "Brian Staveley - The Last Mortal Bond.epub", isOrganized: false }],
      replaceSpace: "",
      stagedAt: "2026-12-20T00:00:00Z",
      queuePosition: 1,
      totalQueued: 1,
    };
    await nextTick();

    const titleInput = wrapper.get('input[placeholder="Unknown title"]');
    const fileInput = wrapper.get('input[placeholder="book.epub"]');
    expect(inputValue(fileInput)).toBe("Brian Staveley - The Last Mortal Bond.epub");

    await titleInput.setValue("The Last Mortal Bond");
    expect(inputValue(fileInput)).toBe("Brian Staveley - The Last Mortal Bond.epub");
  });
});
