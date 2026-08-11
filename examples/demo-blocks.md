# GoStreamingMarkdown Block Format Demo

This demo intentionally exercises every block node supported by the parser.
It also includes inline formatting at block boundaries: **bold**, *italic*, ~~strike~~, `code`, [a link](https://go.dev), and <https://go.dev>.

## Headings
### Level 3 heading
#### Level 4 heading
##### Level 5 heading
###### Level 6 heading

## Paragraphs and line breaks
This is the first paragraph. A blank line separates it from the next paragraph.

This line has a soft break
that remains inside one paragraph.

This line has two trailing spaces  
so it becomes a hard break.
This line uses a backslash for a hard break\
and continues afterwards.

## Fenced code blocks
```go
package main

import "fmt"

func main() {
	fmt.Println("backtick fence")
}
```

~~~python
def greet(name):
    return f"Hello, {name}!"
~~~

```
plain code without a language tag
with blank lines and preserved indentation
```

## Indented code block
    # Four-space indented code
    echo "works without a fence"

	# Tab-indented code is also a code block
	return 42

## Blockquotes
> A single-line blockquote with **inline formatting**.
>
> A multi-line blockquote.
> It can contain a list:
> - quoted item one
> - quoted item two
>
> > Nested blockquote content.

## Unordered lists
- Dash marker
* Asterisk marker
+ Plus marker
- [x] Completed task
- [X] Case-insensitive completed task
- [ ] Pending task
- **Bold first item** followed by normal text
- Item with a continuation line
  continuation text

## Ordered lists
1. First item
2. Second item
3. Third item

7) A list can start at a non-one number
8) The parser preserves the starting number

## Tables
| Name | Status | Notes |
|:-----|:------:|------:|
| Alice | **done** | left aligned |
| Bob | *waiting* | centered |
| Carol | `review` | right aligned |

## Thematic breaks
---

***

___

## Math blocks
Inline math is preprocessed too: $E = mc^2$.

$$
\sum_{i=1}^{n} i = \frac{n(n+1)}{2}
$$

\[
\int_0^\infty e^{-x^2} dx = \frac{\sqrt{\pi}}{2}
\]

## Empty and boundary cases
An empty-looking paragraph is separated by blank lines above and below.

---

The document ends with a normal paragraph so the final block is rendered too.
