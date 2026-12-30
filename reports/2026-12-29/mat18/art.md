# MAT-18 · 画风与定稿

内置 image_gen 生成。首轮比较四种风格后，用户选定以项目夜场、教练席和两张头像为参考的第二稿。定稿已作为主队头球的一个机位接入。截图来自隔离回放第 24 分 29 秒。另见[批量提示词](production-prompts.md)与[全部 118 个镜头](gallery.jpg)。

[四种画风](styles.png) · [细像素头球](header.webp) · [桌面预览](desktop.png) · [手机预览](mobile.png)

## 同场景比较

```text
Use case: stylized-concept. A single professional football manager game art direction comparison board in a wide landscape 16:9 rectangle, precisely four equally sized full bleed 16:9 panels in a 2 by 2 grid. No borders or gutters, no captions, absolutely NO text anywhere. The board compares FOUR VISUALLY DISTINCT visual languages using the exact SAME exciting instant, angle, subject placement, lighting and colors. Each panel will be read at just 344 pixels wide. Heroic, arresting graphic silhouettes, no clutter.

THE IDENTICAL SHOT in each quadrant: Pitch-level close telephoto from the touchline, looking slightly up at a leaping adult male football striker with short dark hair in a vivid scarlet-red short sleeve football jersey with thin ivory trim. He dominates center-left in three-quarter profile facing RIGHT with shoulders and upper body in frame, neck flexed, arching powerfully forward, arms balanced, forehead a hand's breadth from making contact with ONE crisp white and midnight patterned football slightly to the right of center, fully in frame. Trailing adult opponent in royal blue lower at the rear left, clearly secondary. An out-of-focus hint of white goal net at far right. A packed night stadium in rich navy and teal, brilliant white stadium floodlights high against the dark, bright rim light, motion of tiny suspended flecks of water. No real clubs, no brands, no sponsors, no lettering, no shirt numbers, no watermarks, no celebrities. The shirts are simple and unmistakable. Credible athletic anatomy. Each quadrant depicts exactly this same header, never a different event.

TOP LEFT ONLY: lovingly hand-pixeled, premium 1990s arcade soccer game cutscene, clearly visible crisp SQUARE PIXELS on a 240x135 native art grid with boldly stepped contours, controlled clusters, dithering, rich jewel-toned limited palette, fine pixel-crafted facial features. 
TOP RIGHT ONLY: an authentic live action sports press PHOTOGRAPH on a professional 300mm lens, true human proportions, detailed real skin, sweat and fabric, optical bokeh, frozen high shutter speed. 
BOTTOM LEFT ONLY: spectacular hand-inked full color Japanese sports manga, confident black tapered expressive brush marks, angled speed hatching, halftone shadows, dynamic vivid cel highlights and dramatic eyes, athletic adult, NOT pixel art. 
BOTTOM RIGHT ONLY: charming premium low-poly 3D soccer videogame cinematic, visibly sculpted angular geometric planes on skin, jersey, hair and ball, flat-shaded facets, chunky stylized athletic proportions, deep ambient occlusion, glowing dimensional rim light, no outlines, no pixelation.
Each panel edge to edge. Keep the same scale, camera position, player, ball, and background across all four. Strong differences in rendering media are the point. No typography, dividers, UI or decorative frame.
```

## 现有素材风格

参考文件按顺序列出。

- `frontend/public/home/hero-stadium-night-v2.png`
- `frontend/public/home/cta-manager-bench-v2.png`
- `frontend/public/avatars/asian/asian_133.png`
- `frontend/public/avatars/western/western_017.png`

```text
Use case: stylized-concept. Make a NEW original, finished 16:9 landscape IN-GAME event illustration in the exact same world, palette, lighting, pixel scale and art direction as the supplied football manager game's existing art. The FIRST reference is the actual game's nighttime home stadium; match its very dark ink navy sky, luminous ivory stadium lights, sparse gold square glints and yellow-green stand stripe faithfully. The SECOND reference shows the existing dugout's high-quality fine pixel-painted environment. References THREE AND FOUR are the existing 2D pixel roster faces, use their simple black-brown stepped shapes and heroic understated proportions as guidance for how an adult footballer reads. No images pasted on top. No frames, UI, branding, spark lines or written characters, just ONE single crisp piece of match art to fit a 360x200 slot.
Create an atmospheric cinematic close-up of a football header from slightly below. A single male adult forward in saturated vermilion-red shirt with ivory piping and very dark navy shorts in midair, side-on, takes up the central area. He arches his chest and tucks his chin, about to head the small correctly scaled classic white-and-ink ball just a few pixels away from his forehead towards the right. His short dark hair and profile are rim-lit against a luminous bank of white lights high behind him. His expression is focused, iconic simple blocky features and sharp pixel eyes in three-quarter side view following the ball. One secondary small, less bright trailing opposing adult in royal-blue kit lower left. Deep layers of almost black navy stands with sparse golden squares, narrow highlighter green strip, richest color on the main jersey, tiny bright gold flecks caught in the air, barely visible emerald pitch at bottom. Don't show any score or result. 
High-end painterly pixel art, CLEAN fine intentional stepped contours, tiny hand-placed glints, restrained sharp geometric clusters with broad areas of deep flat shadow. Night game. Frame wider than a headshot, leave breathing room all around the ball and head, action centered in middle 70%, top left calm dark, bottom sixth in shadow to receive text added separately. Respect real anatomy and the reference images. Avoid coarse pixel mosaic, realistic skin, photographs, blur, manga, anime speed lines, 3D, big noisy crowd, confetti storm, heavy dithering, excessive detail, any text, numbers, badges or emblems. Wide rectangle.
```

