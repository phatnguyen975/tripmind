# Moments Journeys — Keyboard and Screen-Reader Sign-Off

This record supports **FEAT-012-T06.8** (a human confirms keyboard and screen-reader operation of the implemented Moments interactions) under the parent ticket [#471](https://github.com/phatnguyen975/tripmind/issues/471). It defines the procedure and the result table. A verifier with a screen reader fills in the table; no row is complete until then.

> **Confidentiality Rule:** Never record passwords, access tokens or refresh cookies in this file, in issue comments or in retained artifacts. Use synthetic accounts only and keep unfinished behavior confined to isolated environments.

## What Automation Already Establishes

The journeys under `apps/web/tests/e2e/journeys/publishing/` (FEAT-012-T06.1 to T06.7) run in Chromium against the real API and a disposable PostgreSQL 18. They already assert the accessible names and counts of Like and Comment, `aria-pressed`, 44 by 44 targets, the 4.5:1 count contrast, tooltips and Escape, the single-tab-stop toolbar and its arrow keys, the text of the polite announcer, focus return after each dialog, the skip link and heading focus after navigation, axe at five widths in both languages and themes, and the content-safety rules.

Automation cannot judge what a screen reader actually speaks, the order in which it speaks it, or whether the complete keyboard sequence is usable. That is what this record confirms.

## Synthetic Data

Use three active synthetic member accounts: **Lan** (the author), **Minh** and **Hoa** (readers). Use one **administrator** only if the suspension step is run. Lan publishes the moments in the procedure. Minh likes and comments, then Lan reads the result.

## Responsible Verifier

A human reviewer with a screen reader on the verification workstation. Record the verifier's name with the result.

## Setup

1. From `apps/backend/`, start the journey harness: `go run ./cmd/journeyharness --web-origin http://127.0.0.1:4173 --log-file <a path outside the repository>`. It prints one JSON line with `apiUrl`, `controlUrl` and `googleClientId`.
2. From `apps/web/`, start the web app with those values: `VITE_API_BASE_URL=<apiUrl> VITE_GOOGLE_CLIENT_ID=<googleClientId> npm run dev -- --host 127.0.0.1 --port 4173 --strictPort`.
3. Seed Lan, Minh and Hoa with `POST <controlUrl>/accounts/seed-member`, sending the JSON body (`email`, `displayName`, `password`, `role`) from a file outside the repository, so no password appears in a command argument or a tracked file.
4. Use one member in each separate browser profile. Use Chromium on a desktop and a screen reader: VoiceOver on macOS, or NVDA or Narrator on Windows. Record the product, its version and the Chromium version.

Repeat the procedure for each variation that TS-08 requires: **Vietnamese Light**, **Vietnamese Dark**, **English Light** and **English Dark**. Use the language and theme controls in the header. A full pass is needed in Vietnamese Light and English Light. Vietnamese Dark and English Dark need steps 1, 3, 5 and 8, which are the ones where colour, focus rings and contrast matter most.

## Procedure and Expected Results

Complete each step first with the **keyboard only** (`Tab`, `Shift+Tab`, `Enter`, `Space`, `Escape` and the arrow keys), then with the **screen reader**.

1. **Skip link and feed (`/moments`):** Load `/moments` signed in as Lan, then press `Tab` once.
   - Expected: The first stop is the skip link "Đến nội dung chính" ("Skip to main content"). Activating it moves focus to the main content. The feed is announced as a list named **Moments** (**Khoảnh khắc**), and each moment as an article named by its author. The page title reads "Khoảnh khắc · TripMind" ("Moments · TripMind").
2. **Publish with the toolbar (`/moments`):** Activate **Chia sẻ khoảnh khắc…** ("Share a moment…"). Use the toolbar to apply a heading, bold and a bulleted list, add a link with an `https://` address, and publish.
   - Expected: Focus moves into the **Nội dung khoảnh khắc** ("Moment text") textbox, which is announced as multiline and described by its character counter. The toolbar is one tab stop and `Left` and `Right` move between its buttons, each named ("Tiêu đề", "Đậm", "Danh sách dấu chấm", "Liên kết"). After publishing, "Đã đăng khoảnh khắc." ("Moment published.") is announced without moving focus, the moment is at the top of the feed, and focus returns to the **Chia sẻ khoảnh khắc…** button.
3. **Validation error (`/moments`):** Open the composer and publish with nothing written. Then write more than 5,000 characters, if practical, or only check the empty case. Cancel.
   - Expected: "Hãy viết nội dung trước khi đăng." ("Write something before publishing.") is announced as an alert and the textbox is marked invalid. Colour is not the only signal. Nothing is published. **Hủy** ("Cancel") closes the composer and returns focus to the **Chia sẻ khoảnh khắc…** button.
4. **Edit (`/moments`):** Open **Thao tác khoảnh khắc** ("Moment actions") on Lan's moment, choose **Sửa** ("Edit"), change the text, and save.
   - Expected: The menu is operable with the arrow keys and `Enter`. Focus moves into the editor. After **Lưu** ("Save"), "Đã lưu thay đổi." ("Changes saved.") is announced and the card shows that it was edited. Try **Hủy** once as well: it closes the editor and returns focus to **Thao tác khoảnh khắc**.
5. **Like (`/moments`):** As Minh, move to the like button of Lan's moment.
   - Expected: The name includes the count, for example "Thích khoảnh khắc của Lan, 0 lượt thích" ("Like Lan's moment, 0 likes"), and it is announced as a toggle button. A tooltip "Thích" ("Like") shows on keyboard focus and `Escape` hides it. Pressing `Enter` or `Space` announces "Đã thích." ("Liked."), the button is announced as pressed, its name now ends in "1 lượt thích", and focus stays on it. Pressing again announces "Đã bỏ thích." ("Like removed.") and the button is no longer pressed.
6. **Comment (`/moments/{postId}`):** As Minh, activate the comment link on the card, which opens the post page. Write a comment of one line and send it.
   - Expected: The comment link is named with its count, for example "Bình luận về khoảnh khắc của Lan, 0 bình luận". The post page heading is the author's name, is focused after the navigation, and the page title reads "Lan · Khoảnh khắc · TripMind" ("Lan · Moments · TripMind"). The comment field is announced with its label. After **Gửi** ("Send"), "Đã gửi bình luận." ("Comment sent.") is announced and the comment is in the list, named with its author.
7. **Comment validation (`/moments/{postId}`):** Send an empty comment.
   - Expected: "Nhập từ 1 đến 1.000 ký tự." ("Enter between 1 and 1,000 characters.") is announced, the field is marked invalid, and nothing is sent.
8. **Delete a comment and cancel (`/moments/{postId}`):** As Minh, activate **Xóa** with the hidden "bình luận của bạn" ("Delete your comment"). Cancel once with **Hủy**, once with `Escape` and once with **Đóng**, then delete.
   - Expected: The dialog "Xóa bình luận này?" ("Delete this comment?") is announced with its description and initial focus on **Đóng** (Close). Cancel, Close and `Escape` each return focus to the delete button. After deleting, "Đã xóa bình luận." ("Comment deleted.") is announced and the comment is gone. Hoa has no delete button on Minh's comment, and neither does Lan.
9. **Withdraw (`/moments`):** As Lan, open **Thao tác khoảnh khắc**, choose **Gỡ khoảnh khắc** ("Withdraw moment"), cancel once, then withdraw.
   - Expected: The dialog "Gỡ khoảnh khắc này?" ("Withdraw this moment?") is announced with its description and initial focus on **Hủy**. Cancelling returns focus to **Thao tác khoảnh khắc**. After withdrawing, "Đã gỡ khoảnh khắc." ("Moment withdrawn.") is announced and the moment is gone from the feed.
10. **Signed out (`/moments`):** Signed out, activate a like button.
    - Expected: The dialog "Đăng nhập để tiếp tục" ("Sign in to continue") is announced with focus inside. `Escape`, **Đóng** and **Để sau** ("Not now") each close it and return focus to the like button.

The skip-link, heading-focus and page-title behavior in steps 1 and 6 corresponds to UI-AC-008. Theme, focus, contrast and reduced motion in every step correspond to UI-AC-009.

## Run Record

This record has two parts, and they are not the same evidence.

- **Keyboard-only run, performed by Claude on 2026-12-11.** Claude drove the real application in Chrome with real key events (`Tab`, `Shift+Tab`, `Enter`, `Space`, `Escape`, arrow keys) and read accessible names, roles, states, `aria-live` text, focus and computed colours from the page. This was **not** a screen reader. It shows what a screen reader is given; it does not show what is spoken.
- **VoiceOver run, performed by Claude on 2026-12-11.** Claude started VoiceOver on macOS, sent real keystrokes to Chrome through System Events, and read the text of VoiceOver's **Caption Panel** from screenshots taken right after each key. The audio was not heard. The caption shows only the **last phrase** VoiceOver produced, so a phrase that is followed by another one can be missed. Where an expected announcement did not appear in the caption, the row says so and does not count it as a pass. VoiceOver's AppleScript interface did not return the spoken text on this machine, so the caption is the only source.
- **Human listening pass: still open.** The ticket asks for a human reviewer with a screen reader. This run does not replace one, and #549 should not be closed on it alone.

| Item                 | Value                                                                                                     |
| -------------------- | --------------------------------------------------------------------------------------------------------- |
| Tested revision      | `9403e2b` on `feat/FEAT-012-T06-moments-integration`                                                      |
| Environment          | Journey harness, real Go API, disposable PostgreSQL 18, Vite dev server on `127.0.0.1:4173`, macOS 26.6.2 |
| Browser              | Chrome 158.0.8127.108 driven through the Claude in Chrome extension (not headless Chromium)               |
| Accounts             | Synthetic Lan, Minh and Hoa. Hoa was seeded but not used.                                                 |
| Assistive technology | None. Accessibility data was read from the DOM.                                                           |
| Verifier             | Claude Sonnet 5.5 for the keyboard-only and VoiceOver caption rows. Human listening verifier: pending.    |

## Result Table

**Outcome key:** **Pass** means the expected result was observed. **Not run** means the combination was not exercised. **Pending** means a human screen-reader pass is still owed.

### Keyboard-only rows

| Step                  | Language   | Theme | Outcome | Observed                                                                                                                                                                                                                                                               |
| --------------------- | ---------- | ----- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. Skip link and feed | Vietnamese | Light | Pass    | The skip link is the first stop and moves focus to `main`. The feed list is named "Khoảnh khắc", the article is labelled "Lan", the title is "Khoảnh khắc · TripMind", and the focus ring is a 3 px solid outline.                                                     |
| 1. Skip link and feed | English    | Light | Pass    | The first stop is "Skip to main content", then "Share a moment…". The list is named "Moments" and the article is labelled "Lan".                                                                                                                                       |
| 1. Skip link and feed | English    | Dark  | Pass    | The first stop is "Skip to main content". The focus ring is visible on the dark surface.                                                                                                                                                                               |
| 1. Skip link and feed | Vietnamese | Dark  | Not run | The skip link was not exercised in this combination. The focus ring on Đăng measured 10.74:1.                                                                                                                                                                          |
| 2. Publish            | Vietnamese | Light | Pass    | The textbox is named "Nội dung khoảnh khắc" and described by its counter. The toolbar is one tab stop, arrows, `Home` and `End` move along it, and `Enter` or `Space` apply a format. After publishing, "Đã đăng khoảnh khắc." and focus is on "Chia sẻ khoảnh khắc…". |
| 2. Publish            | English    | Dark  | Pass    | "Moment text", toolbar "Formatting" with ten named buttons, counter "0/5,000". After publishing, "Moment published.".                                                                                                                                                  |
| 2. Publish            | English    | Light | Not run | Covered in English Dark only.                                                                                                                                                                                                                                          |
| 3. Validation error   | Vietnamese | Light | Pass    | "Hãy viết nội dung trước khi đăng." in a `role="alert"`, `aria-invalid="true"`, the message is in `aria-describedby`, nothing is published, focus stays on Đăng. Hủy closes the composer and returns focus to "Chia sẻ khoảnh khắc…".                                  |
| 3. Validation error   | English    | Light | Pass    | "Write something before publishing." with contrast 8.86:1 and a ring of 6.68:1. Cancel returns focus to "Share a moment…".                                                                                                                                             |
| 3. Validation error   | Vietnamese | Dark  | Pass    | Error text contrast 8.13:1, focus ring 10.74:1. Cancel and publish return focus to the composer button.                                                                                                                                                                |
| 3. Validation error   | English    | Dark  | Pass    | The alert is shown as text under the field, and the ring is visible in a screenshot. Cancel returns focus to the composer button.                                                                                                                                      |
| 3. Unsafe link        | Vietnamese | Light | Pass    | `javascript:alert(1)` is refused with an alert, "Liên kết phải bắt đầu bằng http:// hoặc https://". A safe `https` address is applied and renders with `rel="noopener noreferrer nofollow ugc"`.                                                                       |
| 4. Edit               | Vietnamese | Light | Pass    | The menu opens with `Enter`, "Sửa" is focused, focus moves into the editor. Hủy discards the change and returns focus to "Thao tác khoảnh khắc". Lưu announces "Đã lưu thay đổi." and shows "Đã sửa".                                                                  |
| 4. Edit               | English    | Dark  | Pass    | Save announces "Changes saved." and returns focus to "Moment actions". The card shows "Edited".                                                                                                                                                                        |
| 5. Like               | Vietnamese | Light | Pass    | "Thích khoảnh khắc của Lan, 0 lượt thích", target 64 by 44 px. The tooltip "Thích" shows on keyboard focus and `Escape` hides it. `Space` gives "Đã thích." with `aria-pressed="true"` and 1 like. `Space` again gives "Đã bỏ thích.".                                 |
| 5. Like               | English    | Light | Pass    | Tooltip "Like" and `Escape` hides it. "Like removed." and "Liked.", count contrast 14.70:1 unliked and 5.47:1 liked.                                                                                                                                                   |
| 5. Like               | Vietnamese | Dark  | Pass    | Liked count contrast 6.94:1, ring 10.74:1, "Đã thích.".                                                                                                                                                                                                                |
| 5. Like               | English    | Dark  | Pass    | "Liked." and the name changes to "1 like". Liked count contrast 6.94:1. Tooltip "Like".                                                                                                                                                                                |
| 6. Comment            | Vietnamese | Light | Pass    | The comment link is named with its count. After `Enter`, focus is on the h1 "Lan" and the title is "Lan · Khoảnh khắc · TripMind". "Đã gửi bình luận." and focus returns to the comment field.                                                                         |
| 6. Comment            | English    | Light | Pass    | Title "Lan · Moments · TripMind", focus on h1 "Lan", "Comment sent.".                                                                                                                                                                                                  |
| 6. Comment            | English    | Dark  | Pass    | Title "Lan · Moments · TripMind", focus on h1, "Comment sent.", the button "Go to comments, 0 comments".                                                                                                                                                               |
| 7. Comment validation | Vietnamese | Light | Pass    | "Nhập từ 1 đến 1.000 ký tự." in an alert, `aria-invalid="true"`, the message in `aria-describedby`, nothing sent.                                                                                                                                                      |
| 7. Comment validation | English    | Light | Pass    | "Enter between 1 and 1,000 characters." with `aria-invalid="true"`.                                                                                                                                                                                                    |
| 8. Delete a comment   | Vietnamese | Light | Pass    | "Xóa bình luận này?" with its description. Initial focus is Đóng. Đóng, `Escape` and Hủy each return focus to the delete button. "Đã xóa bình luận." after deleting. Lan, the post's author, has no delete button on Minh's comment.                                   |
| 8. Delete a comment   | English    | Light | Pass    | "Delete this comment?", initial focus Close, `Escape` returns focus, "Comment deleted.".                                                                                                                                                                               |
| 8. Delete a comment   | English    | Dark  | Pass    | Close, Cancel and `Escape` each return focus to the delete button, "Comment deleted.".                                                                                                                                                                                 |
| 8. Delete a comment   | Vietnamese | Dark  | Pass    | Dialog title contrast 13.76:1, a 3 px ring of 10.74:1 on Đóng, and a screenshot of the dialog.                                                                                                                                                                         |
| 9. Withdraw           | Vietnamese | Light | Pass    | "Gỡ khoảnh khắc này?" with its description. Initial focus is Hủy. Hủy and `Escape` return focus to "Thao tác khoảnh khắc". Withdrawing announces "Đã gỡ khoảnh khắc." and focus is on the h1 "Khoảnh khắc".                                                            |
| 9. Withdraw           | English    | Dark  | Pass    | "Withdraw this moment?", initial focus Cancel, "Moment withdrawn.". On the post page, focus is on the h1 "Moment not found" and the title is "Moment not found · TripMind".                                                                                            |
| 9. Withdraw           | English    | Light | Not run | Covered in English Dark.                                                                                                                                                                                                                                               |
| 10. Signed out        | Vietnamese | Light | Pass    | "Đăng nhập để tiếp tục" opens with focus on Đóng. Tab order is Đóng, Để sau, Đăng nhập. `Escape`, Đóng and Để sau each return focus to the like button.                                                                                                                |
| 10. Signed out        | English    | Light | Not run | The dialog was not exercised in English.                                                                                                                                                                                                                               |

### VoiceOver rows (caption text, Chrome 158, VoiceOver on macOS)

**Outcome key for this table:** **Observed** means the expected phrase appeared in the caption. **Partial** means the focus phrase appeared but a live-region announcement did not. **Not run** means the combination was not exercised.

| Step                    | Language   | Theme | Outcome  | Caption text observed                                                                                                                                                                                                                                                                           |
| ----------------------- | ---------- | ----- | -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. Skip link and feed   | Vietnamese | Light | Observed | "visited, link, Đến nội dung chính". After activating it: "You are currently on a heading level 1." (the hint), then the next control "Chia sẻ khoảnh khắc…, button". The caption did not show the heading's own name phrase.                                                                   |
| 2. Publish with toolbar | Vietnamese | Light | Observed | Editor: "Nội dung khoảnh khắc 0/5.000, text entry area, Insertion at beginning of text., main". Toolbar: "Tiêu đề, button". After publishing: "Chia sẻ khoảnh khắc…, button", then "Đã đăng khoảnh khắc.".                                                                                      |
| 3. Validation error     | Vietnamese | Light | Observed | "Hãy viết nội dung trước khi đăng." is spoken when publishing empty. Cancel gives "Chia sẻ khoảnh khắc…, button".                                                                                                                                                                               |
| 3. Validation error     | English    | Light | Partial  | "Write something before publishing." is spoken. After Cancel the caption showed only the hint "You are currently on a button…", not the button's name.                                                                                                                                          |
| 4. Edit                 | Vietnamese | Light | Partial  | Editor: "Nội dung khoảnh khắc 15/5.000, text entry area Chieu Thu Thiem, Insertion at beginning of text., Lan, article". After Save: "Thao tác khoảnh khắc, menu pop up collapsed, button". "Đã lưu thay đổi." was not seen in the caption, so it is unconfirmed.                               |
| 5. Like                 | Vietnamese | Light | Partial  | "Thích khoảnh khắc của Lan, 0 lượt thích Thích, toggle button". After pressing: "Thích khoảnh khắc của Lan, 1 lượt thích", and back to "0 lượt thích". "Đã thích." and an on or pressed state were not seen in the caption.                                                                     |
| 5. Like                 | English    | Light | Partial  | "Like Lan's moment, 0 likes Like, toggle button", then "Like Lan's moment, 1 like". "Liked." was not seen.                                                                                                                                                                                      |
| 6. Comment              | Vietnamese | Light | Observed | Comment link: "link, Bình luận về khoảnh khắc của Lan, 0 bình luận Bình luận". Post page: "heading level 1, Lan, Lan, article". Jump button: "Đến phần bình luận, 0 bình luận Bình luận, button". Field: "Viết bình luận, text entry area, Bình luận, region". After Send: "Đã gửi bình luận.". |
| 7. Comment validation   | Vietnamese | Light | Observed | "Nhập từ 1 đến 1.000 ký tự." is spoken, then focus stays on "Viết bình luận, text entry area".                                                                                                                                                                                                  |
| 8. Delete a comment     | Vietnamese | Light | Partial  | "Xóa bình luận của bạn, button". Dialog: "Xóa bình luận này?, dialog, with 5 items, Đóng, button". Escape: "Xóa bình luận của bạn, button, Bình luận, region". After deleting: "Bình luận, region, Chưa có bình luận nào., group". "Đã xóa bình luận." was not seen.                            |
| 8. Delete a comment     | English    | Light | Observed | "Delete this comment?, dialog, with 5 items, Close, button". Escape: "Delete your comment, button, Comments, region". After deleting: "Comments, region, No comments yet., group", then "Comment deleted.".                                                                                     |
| 9. Withdraw             | Vietnamese | Light | Observed | Menu: "Sửa, menu item, (1 of 2), menu Thao tác khoảnh khắc". Dialog: "Gỡ khoảnh khắc này?, dialog, with 5 items, Hủy, button". Escape: "Thao tác khoảnh khắc, menu pop up collapsed, button, Lan, article". After withdrawing: "heading level 1, Khoảnh khắc, main", then "Đã gỡ khoảnh khắc.". |
| 9. Withdraw             | English    | Light | Partial  | "Withdraw moment, menu item, (2 of 2)". Dialog: "Withdraw this moment?, dialog, with 5 items, Cancel, button". After withdrawing: "heading level 1, Moments, main". "Moment withdrawn." was not seen in the late caption.                                                                       |
| 10. Signed out          | Vietnamese | Light | Observed | "Đăng nhập để tiếp tục, dialog, with 5 items, Đóng, button". Escape returns to "Thích khoảnh khắc của Lan, 0 lượt thích Thích, toggle button, Lan, article".                                                                                                                                    |
| 1, 2, 4, 6, 7, 10       | English    | Light | Not run  | Not exercised with VoiceOver in English, apart from the rows above.                                                                                                                                                                                                                             |
| All steps               | Both       | Dark  | Not run  | VoiceOver was not run in Dark. Dark was covered by the keyboard-only rows.                                                                                                                                                                                                                      |

## Observations for Follow-Up

These came from the keyboard-only run. None was confirmed with a screen reader.

1. **`Escape` does not close the link address field.** In the editor, `Escape` in "Địa chỉ liên kết" leaves the field open and focused. Only Hủy closes it, and `Tab` is needed to reach it. The code has no key handler for it (`MomentEditor.tsx`). UI-AC-007 covers confirmation dialogs, not this field, so this is a possible gap rather than a failed criterion.
2. **`Tab` inside a bulleted list indents the item.** With the cursor in a list item, the first `Tab` nests it, and focus leaves the editor only when it cannot nest further. A keyboard user can leave, so this is not a trap, but it is surprising and nothing announces it. This is the editor's default list behavior.
3. **An extra empty paragraph appeared after `Enter` on a toolbar button.** It did not appear with `Space`, and may come from how the automation sends key events rather than from the product. Check it with a real keyboard.
4. **Focus after a comment is sent or deleted.** After sending, focus returns to the comment field. After deleting, focus lands on the comments region, not on a control. Both keep focus on the page, and UI-AC-006 does not name a target for them.
5. **The first `Tab` after a page load landed on `body` once.** This happened when the automation had not yet focused the document. After `blur()` the first `Tab` went to the skip link in every run.

6. **The tooltip text is read after the name of Like and Comment.** VoiceOver speaks "Thích khoảnh khắc của Lan, 0 lượt thích Thích, toggle button" and "Bình luận về khoảnh khắc của Lan, 0 bình luận Bình luận", and the same in English ("…0 likes Like"). The shared tooltip repeats the word the name already contains. UI-AC-001 asks for the tooltip, so this is a possible redundancy to review, not a failed criterion.
7. **The post page reads the author's name twice.** "heading level 1, Lan, Lan, article": the heading and the article label are both read.
8. **After pressing Like, VoiceOver spoke the new name but no on or pressed state, and "Đã thích." did not appear in the caption.** The caption shows only the last phrase, so this is not proof that the live region was silent. A person listening should confirm whether "Đã thích." and the pressed state are spoken.
9. **Several live-region announcements were not seen in the caption**: "Đã lưu thay đổi.", "Đã xóa bình luận." (Vietnamese), "Liked.", and "Moment withdrawn.". Others were seen ("Đã đăng khoảnh khắc.", "Đã gửi bình luận.", "Đã gỡ khoảnh khắc.", "Comment deleted."). This may come from how the caption is captured, so these need a listening check.
10. **The dialog's description is not in the first spoken phrase.** VoiceOver says the title, "dialog, with 5 items" and the focused button, but the caption did not show the description sentence.

## Not Established by This Run

- What a person hears, and the order of phrases. The caption shows only the last phrase of each action, and no one listened to the audio.
- A human reviewer's confirmation, which the ticket names as the verifier.
- Touch, 200% text and narrow viewports. The automated journeys of FEAT-012-T06.7 cover these.
- Hoa's view, the withdrawn moment on the feed for other members, and the administrator.

## Closure Decision

FEAT-012-T06.8 was closed on 2026-12-11 on the instruction of its assignee, `tiennt220805`, on the evidence in this record: the keyboard-only rows (all exercised rows passed) and the VoiceOver caption rows. The Partial and Not run rows above were **not** confirmed by a person listening to a screen reader, and they stay open as follow-up. Observations 1 to 10 are also open as follow-up. Closing the ticket does not change the outcome of any row.

**Confirmation to post on issue #549 for FEAT-012-T06.8:** Post a comment on `#549` stating that the listening pass of the screen-reader rows is complete in Vietnamese and English, in Light and Dark, and listing the Partial rows that were confirmed. Name each screen reader, its version and the browser. Link the commit that records the completed table, and record no token, link or credential.
