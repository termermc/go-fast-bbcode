# BB codes

The list of BB codes you can use to spice up the look of your messages. This page shows a list of all BB codes that are available.

---

## [B], [I], [U], [S] - Bold, italics, underline, and strike-through

Makes the wrapped text bold, italic, underlined, or struck-through.

**Example:**

```text
This is [B]bold[/B] text.
This is [I]italic[/I] text.
This is [U]underlined[/U] text.
This is [S]struck-through[/S] text.
```

**Output:**

This is **bold** text.
This is *italic* text.
This is underlined text.
This is ~~struck-through~~ text.

---

## [COLOR=color], [FONT=name], [SIZE=size] - Text Color, Font, and Size

Changes the color, font, or size of the wrapped text.

**Example:**

```text
This is [COLOR=red]red[/COLOR] and [COLOR=#0000cc]blue[/COLOR] text.
This is [FONT=Courier New]Courier New[/FONT] text.
This is [SIZE=1]small[/SIZE] and [SIZE=7]big[/SIZE] text.
```

**Output:** The text appears in red and blue (#0000cc), in the Courier New font, and at small (9px) and big (26px) sizes.

---

## [URL], [EMAIL] - Linking

Creates a link using the wrapped text as the target.

**Example:**

```text
[URL]https://www.example.com[/URL]
[EMAIL]example@example.com[/EMAIL]
```

**Output:**

[https://www.example.com](https://www.example.com)
[example@example.com](mailto:example@example.com)

---

## [URL=link], [EMAIL=address] - Linking (Advanced)

Links the wrapped text to the specified web page or email address.

**Example:**

```text
[URL=https://www.example.com]Go to example.com[/URL]
[EMAIL=example@example.com]Email me[/EMAIL]
```

**Output:**

[Go to example.com](https://www.example.com)
[Email me](mailto:example@example.com)

---

## [USER=ID] - Profile Linking

Links to a user's profile. This is usually inserted automatically when you mention a user.

**Example:**

```text
[USER=1]Username[/USER]
```

**Output:** [Username](https://xenforo.com/community/members/1/)

---

## [IMG] - Image

Displays an image, using the wrapped text as the URL.

**Example:**

```text
[IMG]https://xenforo.com/community/styles/default/xenforo/xenforo-logo-og.png[/IMG]
```

**Output:**

![xenforo-logo-og.png](https://xenforo.com/community/styles/default/xenforo/xenforo-logo-og.png)

---

## [MEDIA=site] - Embedded Media

Embeds media from approved sites into your message. Using the media button in the editor toolbar is recommended.

Approved sites: Apple Music, Bluesky, Can I use, Dailymotion, Facebook, Flickr, Giphy, Imgur, Instagram, Pinterest, Reddit, SoundCloud, Spotify, TikTok, Tumblr, Twitch, X, Vimeo, YouTube

**Example:**

```text
[MEDIA=youtube]kQ0Eo1UccEE[/MEDIA]
```

**Output:** *An embedded YouTube player would appear here.*

---

## [LIST] - Lists

Displays a bulleted or numbered list.

**Example:**

```text
[LIST]
[*]Bullet 1
[*]Bullet 2
[/LIST]
[LIST=1]
[*]Entry 1
[*]Entry 2
[/LIST]
```

**Output:**

- Bullet 1
- Bullet 2

1. Entry 1
2. Entry 2

---

## [LEFT], [CENTER], [RIGHT] - Text alignment

Changes the alignment of the wrapped text.

**Example:**

```text
[LEFT]Left-aligned[/LEFT]
[CENTER]Center-aligned[/CENTER]
[RIGHT]Right-aligned[/RIGHT]
```

**Output:** Each line is aligned left, center, or right.

---

## [QUOTE] - Quoted text

Displays text quoted from another source. You can also name the source.

**Example:**

```text
[QUOTE]Quoted text[/QUOTE]
[QUOTE=A person]Something they said[/QUOTE]
```

**Output:**

> Quoted text

> **A person said:**
> Something they said

---

## [SPOILER] - Text containing spoilers

Hides text that may contain spoilers. The viewer has to click it to see it.

**Example:**

```text
[SPOILER]Simple spoiler[/SPOILER]
[SPOILER=Spoiler Title]Spoiler with a title[/SPOILER]
```

**Output:** A "Spoiler" button and a "Spoiler: Spoiler Title" button, each revealing its content when clicked.

---

## [ISPOILER] - Inline text containing spoilers

Hides spoiler text inline with normal content. The viewer has to click it to see it.

**Example:**

```text
You have to click the following [ISPOILER]word[/ISPOILER] to see the content.
```

**Output:** You have to click the following *(hidden word)* to see the content.

---

## [CODE] - Programming code display

Displays text in one of several programming languages, with syntax highlighting where possible.

**Example:**

```text
General code:
[CODE]General
code[/CODE]

Rich code:
[CODE=rich][COLOR=red]Rich[/COLOR]
code[/CODE]

PHP code:
[CODE=php]echo $hello . ' world';[/CODE]

JS code:
[CODE=javascript]var hello = 'world';[/CODE]
```

**Output:**

Code:

```text
General
code
```

Rich (BB code): "Rich" shown in red, followed by "code".

PHP:

```php
echo $hello . ' world';
```

JavaScript:

```javascript
var hello = 'world';
```

---

## [ICODE] - Inline programming code display

Displays code inline with normal post content. Syntax is not highlighted.

**Example:**

```text
Inline code sections [ICODE]are a convenient way[/ICODE] of displaying code inline.

Rich formatting within inline code sections [ICODE=rich]is [COLOR=red]also[/COLOR] [U]supported[/U][/ICODE].
```

**Output:**

Inline code sections `are a convenient way` of displaying code inline.

Rich formatting within inline code sections `is also supported` (with "also" in red and "supported" underlined).

---

## [INDENT] - Text indent

Indents the wrapped text. You can nest it for larger indents.

**Example:**

```text
Regular text
[INDENT]Indented text[/INDENT]
[INDENT=2]More indented[/INDENT]
```

**Output:** "Indented text" is indented 20px and "More indented" is indented 40px.

---

## [TABLE] - Tables

Special markup for displaying tables in your content.

**Example:**

```text
[TABLE]
[TR]
[TH]Header 1[/TH]
[TH]Header 2[/TH]
[/TR]
[TR]
[TD]Content 1[/TD]
[TD]Content 2[/TD]
[/TR]
[/TABLE]
```

**Output:**

| Header 1  | Header 2  |
| --------- | --------- |
| Content 1 | Content 2 |

---

## [HEADING=level] - Headings levels 1 to 3

Marks text as a structured heading so machines can read it more easily.

**Example:**

```text
[HEADING=1]Major heading[/HEADING]
This text comes under a major heading, used to separate the primary sections of an article.

[HEADING=2]Minor heading[/HEADING]
When you need to subdivide the primary sections of an article, use a level 2 minor heading.

[HEADING=3]Subheading[/HEADING]
If you require additional subdivision, you may drop to level 3.
```

**Output:** The headings render as HTML h2, h3, and h4, each with a permanent anchor link, followed by its paragraph text.

---

## [PLAIN] - Plain text

Disables BB code translation on the wrapped text.

**Example:**

```text
[PLAIN]This is not [B]bold[/B] text.[/PLAIN]
```

**Output:** This is not [B]bold[/B] text.

---

## [ATTACH] - Attachment insertion

Inserts an attachment at the specified point. If the attachment is an image, a thumbnail or full-size version is inserted. This is usually inserted by clicking the appropriate button.

**Example:**

```text
Thumbnail: [ATTACH]123[/ATTACH]
Full size: [ATTACH=full]123[/ATTACH]
```

**Output:** *The contents of the attachments would appear here.*

---

## [GALLERY=option] - Gallery embed

BB code for displaying gallery media items and albums.

**Example:**

```text
[GALLERY=media, X]Gallery BB Code[/GALLERY]
```

**Output:** The source page shows the same raw text here (`[GALLERY=media, X]Gallery BB Code[/GALLERY]`) because X is a placeholder ID that doesn't point to a real item.