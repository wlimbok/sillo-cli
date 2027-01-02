# 画图规范

图只表达这张图当前的接线。节点和边必须与接线一致。接线变了，同一改动里更新图。不画图里没有的节点，也不画还没接上的边。

图底是白色。节点不能重叠，彼此之间留出空隙。图的左上方尽量有一条紧凑的横排图例，只出现在命令写出的 SVG 里，不写进 DOT。贴不上时 SVG 仍是这张图。前面四格连在一起，无边框，字写在格子里，依次是入口、锁、等待、异步。后面每个图示的右边写较小的中文和英文：黑圆是系统，正方形是节点，菱形是路由，圆是组件，双线正方形是子图，实线是后继，虚线是分支，点线是供数。下面的形状和颜色是外观，不规定用哪种画图工具实现。

## 节点

节点上同时写节点名和类型。节点名是它在图里的名字。类型是它的类型名，没有类型的写成 `Custom`。子图没有 `id` 时类型名是 `Subgraph`，组件的类型名是 `Component`。同一种类型可以出现多次，靠节点名区分。节点名在上，字号只比类型名略小、字重正常、颜色更淡。类型名在下，是主文字，字号更大、字重更重。形状按下面的表，不按类型名：`Custom` 的 router 仍是菱形，`Custom` 的 dock 仍涂黄。资源节点没有单独的形状，按其他节点画。

每张编译成功的图都有 START 和 END。它们不是 JSON 里写的节点。START 用实线接到 `entry`，`exit` 用实线接到 END。两个都是黑圆，只写 START 或 END，不写节点名，也不按 dock 涂黄。`entryKeymap` 和 `exitKeymap` 打在这条已经有的实线上时，不再另画点线。子图和 Component 在父图里仍是一个节点，不画出它们内部。另画一张子图时才画那张子图自己的 START 和 END。另画一份组件时画这份组件自己的节点和边，不画 START 和 END；里面嵌的组件和子图同样不展开。

| 种类 | 形状 | 填充 | 边框 |
| --- | --- | --- | --- |
| START、END | 圆 | `#111111` | `#111111`，只有类型名，白色 |
| Component | 圆 | 白 | `#111111`，节点名 `#6B7280`，类型名 `#1F2937` |
| router | 菱形 | `#F3F4F6` | `#D1D5DB`，节点名 `#6B7280`，类型名 `#1F2937` |
| 子图节点 | 双线圆角矩形 | 白 | `#4B5563`，节点名 `#6B7280`，类型名 `#1F2937` |
| 其他节点 | 圆角矩形 | 白 | `#D0D5DD`，节点名 `#6B7280`，类型名 `#1F2937` |
| 锁 | 圆角矩形 | `#EDE0F5` | `#CDB4E0`，节点名 `#6B7280`，类型名 `#1F2937` |

子图节点在父图里只占一个节点，不展开里面的图。要画内部时另画一张图。工具做不出双线时，用更粗的 `#4B5563` 边框，形状仍是圆角矩形。router 无论是不是 builtin，都用菱形。锁是 `AcquireMutex` 和 `ReleaseMutex`，形状仍是圆角矩形，只改成偏紫的底色和边框。

## Dock

黄色只表示 dock，不表示节点种类，也不改变形状。dock 的填充是 `#F8E7A0`，边框是 `#E6C86A`，比同形状的普通节点略粗。子图节点是 dock 时仍是双线圆角矩形，router 是 dock 时仍是菱形。dock island 里的普通后继保持它自己的颜色。Component 只有自己是 dock 时才涂黄。

## Component

Component 在父图里只占一个圆形节点，不展开内部。节点名是它在父图里的名字，类型名是 `Component`。内部节点和内部边不画。要画内部时另画这份组件，不把它摊进父图，也不画 START 和 END。接到这个节点的边按边的规范画，蓝色只到这个圆。

## 边

线的形状区分三种。粗细只再把供数和另外两种分开。三种都要画得清楚，不用发丝线。普通后继是实线，基准粗细。router 的 `next` 是分支可以到达的范围，不是一条边，不画实线；它的分支才是边，画虚线。条件边是虚线，和普通边一样粗，间隔比线段短。供数是点线，只比普通边略细，箭头不填充。三种的默认颜色都另说。

`Await` 和 `AddAsync` 只改条件边的颜色，不改成别的形状，也不改粗细。`Await` 是 `#EA580C`。`AddAsync` 是 `#2563EB`。其余条件边是 `#374151`。普通边是 `#374151`。供数也是 `#374151`，不用浅色。

`Await` 涂在等别名的那条边上，不涂在写出 `As` 的那条边上。同步 dock 的条件边保持 `#374151`，即使目标是黄节点。蓝色只到异步 dock，不延伸进它的 island。

keymap 打在 `Next` 目标上时，不再另画一条点线。keymap 打到别的节点时，画点线。

# Drawing spec

A diagram shows only that graph's current wiring. Nodes and edges must match the wiring. When the wiring changes, update the diagram in the same change. Do not draw a node that is not in the graph, and do not draw an edge that is not wired.

The background is white. Nodes do not overlap, and a gap is kept between them. The command tries to put a compact horizontal legend at the top left of the SVG it writes. The legend is not written into the DOT file. If it cannot be placed, the SVG is still the graph. Four joined cells come first, with no border and the words inside, in order: dock, lock, await, and async. After them, each sample has the smaller Chinese and English caption on its right: a black circle is system, a square is a node, a diamond is a router, a circle is a component, a double-lined square is a subgraph, a solid line is next, a dashed line is a branch, and a dotted line is a keymap. The shapes and colors below are the appearance. They do not require a particular drawing tool.

## Nodes

A node shows both its name and its type. The name is the node's name in the graph. The type is its type name, and a node with no type is labeled `Custom`. A subgraph with no `id` is labeled `Subgraph`. A component is labeled `Component`. The same type may appear more than once; the name distinguishes those nodes. The name sits above: only a little smaller than the type, regular weight, and lighter. The type sits below and is the primary text: larger and heavier. The shape comes from the table below, not from the type name: a `Custom` router is still a diamond, and a `Custom` dock is still yellow. A resource has no shape of its own; draw it as any other node.

Every graph that compiles has START and END. They are not nodes written in the JSON. START has a solid edge to `entry`, and `exit` has a solid edge to END. Both are black circles. They show only START or END, with no node name, and the dock rule does not recolor them. An `entryKeymap` or `exitKeymap` on that existing solid edge is not drawn again as a dotted line. A subgraph or Component stays one node in the parent diagram; do not draw its inside. A subgraph's own START and END appear only when that subgraph is drawn on its own. Drawing a component file draws that component's own nodes and edges, with no START or END, and a component or subgraph nested inside it stays one node.

| Kind | Shape | Fill | Border |
| --- | --- | --- | --- |
| START, END | circle | `#111111` | `#111111`, type name only, white |
| Component | circle | white | `#111111`, name `#6B7280`, type `#1F2937` |
| router | diamond | `#F3F4F6` | `#D1D5DB`, name `#6B7280`, type `#1F2937` |
| subgraph node | double-lined rounded box | white | `#4B5563`, name `#6B7280`, type `#1F2937` |
| any other node | rounded box | white | `#D0D5DD`, name `#6B7280`, type `#1F2937` |
| lock | rounded box | `#EDE0F5` | `#CDB4E0`, name `#6B7280`, type `#1F2937` |

A subgraph node is one node in the parent diagram. Do not expand the graph inside it. Draw that inner graph as a separate diagram when it is needed. If a tool cannot draw a double line, use a thicker `#4B5563` border and keep the rounded box. A router is a diamond whether or not it is a builtin. A lock is `AcquireMutex` or `ReleaseMutex`. It stays a rounded box and only changes to the light purple fill and border.

## Dock

Yellow means dock. It is not a node kind, and it does not change the shape. A dock's fill is `#F8E7A0` and its border is `#E6C86A`, slightly thicker than a normal node of the same shape. A dock subgraph node stays a double-lined rounded box. A dock router stays a diamond. A normal successor inside a dock island keeps its own color. A Component is yellow only when that node itself is a dock.

## Component

A Component is one circular node in the parent diagram. Do not expand its inside. The name is its name in the parent graph. The type is `Component`. Do not draw its inner nodes or inner edges. Draw the component file itself when its inside is needed. That diagram has no START or END. Edges that reach this node follow the edge rules. Blue stops at this circle.

## Edges

Shape distinguishes three kinds of line. Thickness only sets the data feed apart. All three are drawn heavy enough to read, not as hairlines. An ordinary successor is solid, at the base thickness. A router's `next` is the range its branches may reach, not an edge, so it is not drawn solid. The branches are the edges, and they are dashed. A condition edge is dashed, the same thickness as an ordinary line, with a gap shorter than the dash. A data feed is dotted, only slightly thinner than an ordinary line, with an unfilled arrowhead. The default color of each kind is given separately.

`Await` and `AddAsync` change only the color of a condition edge. They do not change its shape or its thickness. `Await` is `#EA580C`. `AddAsync` is `#2563EB`. Every other condition edge is `#374151`. An ordinary line is `#374151`. A data feed is also `#374151`, not a light gray.

Orange marks the edge that waits on an alias, not the edge that writes `As`. A synchronous condition into a dock stays `#374151` even when the target is yellow. Blue stops at the async dock and does not continue into its island.

A keymap onto the `Next` target is not drawn a second time as a dotted line. A keymap onto any other node is a dotted line.
