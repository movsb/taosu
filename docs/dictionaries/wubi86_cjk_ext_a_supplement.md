# Unicode扩展A区补充词库核对记录

目标文件：`dicts/internal/wubi86_cjk_ext_a_supplement.txt`。

## 范围及字集

采用Unicode18.0的 `CJK Unified Ideographs Extension A` 区块：`U+3400–U+4DBF`，共6592字。以新增前6份内置词库的16565字为基准，其中扩展A已有77字；剩余6515字，排除657字，补充5858字。新增后内置字集合计22423字，扩展A覆盖5935字。

原有6份词库不修改、不删除其已有字。本次文件严格等于筛选后的差集，不把扩展A整表重复加入。

## 简繁筛选规则

沿用基本区补充的规则：使用 [Unicode18.0 Unihan](https://www.unicode.org/Public/18.0.0/ucd/Unihan.zip) 的 `Unihan_Variants.txt`。缺字仅在 `kSimplifiedVariant` 含非自身目标、且 `kTraditionalVariant` 为空时排除，对应 [UAX #38 §3.7.1](https://www.unicode.org/reports/tr38/#Simplified_and_Traditional_Chinese_Variants) 的仅繁体情形。

简繁兼用、双向关系、映射含自身或未标注简繁关系的字保留。本轮双向关系保留字为㳽。未被排除不代表认定为规范简体，也不代表只用于中文；字集还包含古字、异体字、部件以及其他地区用字。本轮不另作语种过滤。

## 五笔编码来源

- [CNMan扩展A数据库](https://github.com/CNMan/UnicodeCJK-WuBi/blob/master/CJK-A.txt)：只取第三列86版，明确不用第四、五列的98版、新世纪版编码。
- [Rime五笔86](https://github.com/rime/rime-wubi/blob/master/wubi86.dict.yaml)：覆盖本次缺字5848字。CNMan编码在Rime登记码中存在时采用该码；不匹配时采用Rime最长登记码，保留来源差异记录。
- [wubi86-super](https://github.com/lxgw/wubi86-super/blob/main/wubi86_super.dict.yaml)：交叉比较，覆盖5857字；该表继承CNMan，不能当作完全独立的佐证。
- [sdcb的86版拆字资料](https://github.com/sdcb/wubi86-viewer/blob/main/data-src/data-wubi-v86.tsv)：覆盖269字，辅助比较；不把该文件称为微软原版词库。

外部极点主表不覆盖本轮新增扩展A字，不能据它声称已核对扩展A全码。

新增全码长度：三码301字、四码5557字。三码是自然全码，不人为补长；不从所有四码生成简码。每字一个采用全码，允许不同字重码；按编码和Unicode码位排序。

字典抽查确认：

- [㐁 GLWI](https://zdic.net/hans/㐁)，与Rime及拆字资料一致，修正CNMan的G K W I次序。
- [㐦 VGNN（86）、EGNN（98）](https://www.guoxuedashi.com/zidian/jg_21015a.html)。
- [䀌 VFDL](https://www.glbd.net/a/zidian/zi-16396)。
- [䬢 WYVV（86）、WVVT（98）](https://www.hanyuguoxue.com/zidian/zi-19234)，本轮同类飠部冲突明确沿用86版WYV序列，不直接采用另一版WP序列。
- [䲭 QAWO（86）、QAQO（98）](https://www.guoxuedashi.com/zidian/jg_27294z.html)。

`㹖 true` 是有效的四字母全码，不是布尔值；直接按文本处理，不通过可能将其解释成布尔值的YAML解析。

## 来源差异及取舍

共92字的资料不一致，逐项列出。`—` 表示该参照未覆盖；Rime登记码也可能含简码或另一拆法，本文件只采用指定全码。

| 字 | Unicode | 采用全码 | CNMan86 | Rime登记码 | 扩充表登记码 | 拆字资料 | 选择依据 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 㐁 | U+3401 | glwi | gkwi | glwi | gkwi | glwi | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㐦 | U+3426 | vgnn | wfgn | vgnn | wfgn | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㐪 | U+342A | ybwu | gbwi | ybwu | gbwi | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㒨 | U+34A8 | wvtn | wwfn | wvtn | wwfn | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㓸 | U+34F8 | nngj | anfj | nngj | anfj | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㔳 | U+3533 | ayvm | awym | ayvm | awym | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㕚 | U+355A | cyyi | cui | cyyi | cui | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㖂 | U+3582 | kjnt | kjxt | kjnt | kjxt | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㘴 | U+3634 | kwfd | kwff | kwfd | kwff | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㙧 | U+3667 | fgjl | fgal | fgjl | fgal | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㜼 | U+373C | vllg | vccg | vllg | vccg | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㠘 | U+3818 | mvgw | mwfw | mvgw | mwfw | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㩅 | U+3A45 | rgjl | rgal | rgjl | rgal | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㩮 | U+3A6E | rvgr | rwfr | rvgr | rwfr | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㯶 | U+3BF6 | sobt | sqot | sobt | sqot | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㯺 | U+3BFA | shns | ahns | shns | ahns | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㰒 | U+3C12 | svqb | swfb | svqb | swfb | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㳤 | U+3CE4 | iyay | iuau | iyay | iuau | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㵯 | U+3D6F | imdo | imgo | imdo | imgo | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㵰 | U+3D70 | ivgw | iwfw | ivgw | iwfw | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㶅 | U+3D85 | ivqb | iwfb | ivqb | iwfb | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㸑 | U+3E11 | vmgo | wfmo | vmgo | wfmo | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㹛 | U+3E5B | trdt | trgt | trdt | trgt | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㺞 | U+3E9E | qtvw | qtww | qtvw | qtww | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㺪 | U+3EAA | ghyy | ghy | ghyy | ghy | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㻮 | U+3EEE | gqfi | gwfi | gqfi | gwfi | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㼵 | U+3F35 | jggn | jghn | jggn | jghn | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 㾴 | U+3FB4 | usjg | useg | usjg | useg | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䀌 | U+400C | vfdl | vfhl | vfdl | vfhl | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䂖 | U+4096 | dykf | dyi | dykf | dyi | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䃯 | U+40EF | dirs | dris | dirs | dris | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䄵 | U+4135 | tahj | tghf | tahj | tghf | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䄼 | U+413C | tglw | tgkw | tglw | tgkw | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䇧 | U+41E7 | tglw | tgkw | tglw | tgkw | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䇱 | U+41F1 | tlqu | tltu | tlqu | tltu | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䇳 | U+41F3 | tdnt | tdxy | tdnt | tdxy | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䋴 | U+42F4 | xdbs | xcbs | xdbs | xcbs | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䑂 | U+4442 | evgw | ewfw | evgw | ewfw | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䑮 | U+446E | tees | tems | tees | tems | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䕟 | U+455F | avmw | awfw | avmw | awfw | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䖠 | U+45A0 | jnyy | jmyy | jnyy | jmyy | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䖰 | U+45B0 | frey | jrey | frey | jrey | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䘽 | U+463D | purq | puvq | purq | puvq | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䙚 | U+465A | tvge | wvge | tvge | wvge | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䙴 | U+4674 | sdbb | sdnb | sdbb | sdnb | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䚤 | U+46A4 | qejc | qejy | qejc | qejy | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䛖 | U+46D6 | yjxt | yjnt | yjxt | yjnt | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䞖 | U+4796 | fhay | fhai | fhay | fhai | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䢉 | U+4889 | vtle | wfte | vtle | wfte | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䣋 | U+48CB | tobh | esbh | tobh | esbh | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䦸 | U+49B8 | ujmc | ujmy | ujmc | ujmy | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䨫 | U+4A2B | fswq | fswt | fswq | fswt | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬢 | U+4B22 | wyvv | wpvn | wyvv | wpvn | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬨 | U+4B28 | wyvv | wpqv | wyvv | wpqv | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬮 | U+4B2E | wyvw | wpnw | wyvw | wpnw | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬱 | U+4B31 | wyvg | wpsg | wyvg | wpsg | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬴 | U+4B34 | wyvs | wpgs | wyvs | wpgs | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬵 | U+4B35 | wyvw | wpyw | wyvw | wpyw | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬷 | U+4B37 | wyvq | wpqq | wyvq | wpqq | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬸 | U+4B38 | wyve | gqce | wyve | gqce | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬺 | U+4B3A | wyvd | wpud | wyvd | wpud | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬻 | U+4B3B | wyvt | wpdy | wyvt | wpdy | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬼 | U+4B3C | wvye | wpke | wvye | wpke | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬽 | U+4B3D | wyvq | wpuq | wyvq | wpuq | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䬿 | U+4B3F | wyvn | wpnn | wyvn | wpnn | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭂 | U+4B42 | wyvc | wpkc | wyvc | wpkc | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭄 | U+4B44 | wyvh | wpgh | wyvh | wpgh | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭊 | U+4B4A | wyvd | wpad | wyvd | wpad | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭋 | U+4B4B | wyvs | wpws | wyvs | wpws | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭍 | U+4B4D | wyvl | wpgl | wyvl | wpgl | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭎 | U+4B4E | wyvs | wpas | wyvs | wpas | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭏 | U+4B4F | wyva | wpya | wyva | wpya | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭐 | U+4B50 | wyvn | wpun | wyvn | wpun | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭖 | U+4B56 | wyvo | wpyo | wyvo | wpyo | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭗 | U+4B57 | wyvq | wpuq | wyvq | wpuq | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭙 | U+4B59 | wyvj | wpaj | wyvj | wpaj | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭚 | U+4B5A | wyvf | wpuf | wyvf | wpuf | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭛 | U+4B5B | wyvt | wpnt | wyvt | wpnt | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭜 | U+4B5C | wyvi | wpdi | wyvi | wpdi | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭝 | U+4B5D | wvyj | wpwj | wvyj | wpwj | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭟 | U+4B5F | wyvs | wpas | wyvs | wpas | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭠 | U+4B60 | wyvo | wpyo | wyvo | wpyo | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭥 | U+4B65 | wyve | wpue | wyve | wpue | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭦 | U+4B66 | wyvf | wpaf | wyvf | wpaf | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭧 | U+4B67 | wyvi | wpyi | wyvi | wpyi | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭨 | U+4B68 | wyvk | wpmk | wyvk | wpmk | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䭩 | U+4B69 | wyvd | wpyd | wyvd | wpyd | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䮮 | U+4BAE | cswq | cswt | cswq | cswt | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䯖 | U+4BD6 | mtye | meye | mtye | meye | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䲭 | U+4CAD | qawo | qgdj | qawo | qgdj | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䴑 | U+4D11 | lllo | ccco | lllo | ccco | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |
| 䶒 | U+4D92 | yjfv | yfvj | yjfv | yfvj | — | 与CNMan不一致，取Rime最长登记码；不使用98或06列 |

## Rime未覆盖字

这10字位于扩展A末段；CNMan86与扩充表的登记码一致，但两表有来源继承关系。未把它们描述为逐字经过独立字典验证的官方标准码。

| 字 | Unicode | 采用全码 |
| --- | --- | --- |
| 䶶 | U+4DB6 | hrjh |
| 䶷 | U+4DB7 | kqn |
| 䶸 | U+4DB8 | ktcy |
| 䶹 | U+4DB9 | bte |
| 䶺 | U+4DBA | emwy |
| 䶻 | U+4DBB | epqn |
| 䶼 | U+4DBC | ewcn |
| 䶽 | U+4DBD | eqbt |
| 䶾 | U+4DBE | vwqw |
| 䶿 | U+4DBF | wyvn |

## 核验边界与静态检查

此次“核对”指对公开86码表做完整集合比较、记录冲突并对代表性冲突查字典，不等于5858字全部逐字人工拆分。CNMan、Rime和扩充表部分数据存在继承关系，表间相同不能视作多份独立证据；本表不冒称王码官方原版导出表。差异采用值已全部记录，便于后续按字形逐字复核。

已校验：新增字全部在扩展A范围内；等于筛选后差集；与现有词库不重复；无被排除的繁体字混入；每字一个由a–y构成的三或四字母全码；按编码、码位排序；覆盖计数一致；原有文件内容未变。未编译、未运行输入法、未修改加载或构建脚本。

## 输入快照

| 输入 | SHA256 |
| --- | --- |
| taosu-unicode18-Unihan_Variants.txt | `4ccfd34b08ac7b9c14353f6668ba43e3796d85c4cdce7952b635be16015aafa2` |
| taosu-unicode18-Blocks.txt | `a58f8d322f3c5e254f9f97b1cbf76a454a7e02de6ac35619a5e4f27aaabfd553` |
| taosu-cnman-CJK-A.txt | `8a2f83b7a7678dae675dd4eb0ad927630ea77eaa19a06593f0b3ad52da8a49b0` |
| taosu-rime-wubi86.dict.yaml | `f833d86b72341fe82e069a425b6625f29ef85f1bc0f34f6fb7975fe514888b5a` |
| taosu-wubi86-super.dict.yaml | `fc946267fa498d2fd89529cc5556f2476aa67da3388bd98dcde39d1f60c589d6` |
| taosu-microsoft-wubi86.tsv | `0557bfcb2e18699d2ebab2234ef90491734d7cfb064f09fb8ef1331ea17e8fb7` |
| wubi86_8105_supplement.txt | `806efd8140a18b486b67b581a7fb1c5768ca5c4d192efc192ac371f58dd08b48` |
| wubi86_cjk_basic_supplement.txt | `82dd16d977c7f5aae8df95d4ff1f5fde597fd0239a65a51851ca249c6901b7fa` |
| wubi86_level_1.txt | `b927cf5bbe406115958e4253f9a31cc291033804583d56c4608990b78d62943f` |
| wubi86_level_2.txt | `1d31351b567635dcf7fb2addaf015d1365129c3752247915eae32e124e18964d` |
| wubi86_level_3.txt | `5e4815b636750943299c851014bbb158c543e4027facaaaeb77d3005369fcf28` |
| wubi86_level_4.txt | `6863fa6bb4b26b750535970b9821ebcd3c3bbb0768e8138ef141b4fbe1ee5278` |

排除集合按码位排序后的UTF-8串SHA256：`82eac1c6f12600719c62f17c350eaf8aafde9881889c409339ca8f16691cc339`。
