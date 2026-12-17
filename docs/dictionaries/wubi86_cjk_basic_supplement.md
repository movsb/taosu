# Unicode基本汉字区补充词库核对记录

目标文件：`dicts/internal/wubi86_cjk_basic_supplement.txt`。

范围仅限 `U+4E00–U+9FFF`。以添加本文件前的5份内置词库为基准，原有8230字中7957字位于基本区。基本区剩余13035字，筛除4700字，新增8335字。新增后内置字集合计16565字，基本区覆盖16292字。

## 简繁筛选口径

使用 [Unicode 18.0.0 Unihan](https://www.unicode.org/Public/18.0.0/ucd/Unihan.zip) 的 `Unihan_Variants.txt`，按 [UAX #38 §3.7.1](https://www.unicode.org/reports/tr38/#Simplified_and_Traditional_Chinese_Variants) 分类。

仅当一个缺字的 `kSimplifiedVariant` 含非自身目标、且 `kTraditionalVariant` 为空时排除。此规则对应Unicode所述“用于繁体、不用于简体”的情况。`國、學、體、臺、灣` 等在此次新增范围中被排除。

双向关系、映射含自身、简繁兼用或无简繁标注的字不据此删除。Unihan关系是非正式映射，不能替代规范字表；未被排除并不代表规范简体，也不代表只用于中文。本轮保留古字、异体字、部件及其他地区用字，不另做语种过滤。原有5份词库保持不变，筛选只针对新增字。

保留的双向关系字：刾、復、戠、揾、臤、蔂、裡、霡。其中 `復、裡` 也保留，因为Unihan18把它们列为包含自身的双向映射；如要按现代大陆简体习惯进一步精简，应另列覆盖规则，不能把本轮数据描述成“纯简体字集”。

## 编码来源和选择

- [CNMan/UnicodeCJK-WuBi](https://github.com/CNMan/UnicodeCJK-WuBi/blob/master/CJK.txt)：只读取第三列86版全码；不使用98版或新世纪版列。
- [Rime五笔86](https://github.com/rime/rime-wubi/blob/master/wubi86.dict.yaml)：用于交叉比较；CNMan不匹配时取Rime最长登记码，不把短码截长或填充。
- [wubi86-super](https://github.com/lxgw/wubi86-super/blob/main/wubi86_super.dict.yaml)：补齐较新字符和空码；该表继承CNMan，不能算作完全独立的佐证。
- 项目原外部极点主表：用于比较，不会因此默认加载整份外部词库。
- [sdcb/wubi86-viewer的字根拆解数据](https://github.com/sdcb/wubi86-viewer/blob/main/data-src/data-wubi-v86.tsv)：辅助比较；它不是该仓库的微软词库导出表，不把它称为微软原版全码。

本表是按上述公开实现整理的全码表，包含三码自然全码，不冒称王码官方原版导出表。三者有继承关系，表间一致不等于每字均经过独立字典或人工字根验证。

本次共69字存在参考资料差异、单项空码或拆字资料不同，取舍逐项列于下表。其余字的CNMan全码与已覆盖的Rime、极点及扩充表一致。

## 来源差异及取舍

`—` 表示该资料无编码。括号内可能有简码或另一字形的取码；本文件只保留“采用全码”列。

| 字 | Unicode | 采用全码 | CNMan86 | Rime登记码 | 极点登记码 | 扩充表登记码 | 拆字资料 | 选择依据 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 伳 | U+4F33 | wann | trff | wann | wann | wann | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 佀 | U+4F40 | whnn | wnhn | whnn | whnn | wnhn | whnn | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 僫 | U+50EB | wgfn | wgfn | wgfn、wghn | wgfn、wghn | wgfn | wghn | CNMan第三列；Rime已有候选时要求编码一致 |
| 冑 | U+5191 | mef | mef | mef | mef | mef | mmff | CNMan第三列；Rime已有候选时要求编码一致 |
| 剤 | U+5264 | yjjh | yjjh | yjfj、yjjh | yjfj、yjjh | yjjh | yjfj | CNMan第三列；Rime已有候选时要求编码一致 |
| 勧 | U+52E7 | rwyl | tdhl | rwyl | rwyl | tdhl | rwyl | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 叀 | U+53C0 | gjhc | gmcu | gjhc | gjhc | gmcu | gmcu | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 哖 | U+54D6 | krhf | ipbf | krhf | krhf | krhf | krhf | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 嘅 | U+5605 | kvcq | gghg | kvcq | kvcq | kvcq | kvcq | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 夒 | U+5912 | dhht | ghtt | dhht | dhht | ghtt | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 夓 | U+5913 | vdht | wfdt | vdht | vdht | wfdt | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 娮 | U+5A2E | vyg | llb | vyg | vyg | vyg | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 婣 | U+5A63 | vjgg | vjgg | vjgg、vthh | vjgg、vthh | vjgg | vthh | CNMan第三列；Rime已有候选时要求编码一致 |
| 巎 | U+5DCE | mdht | mght | mdht | mdht | mght | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 弻 | U+5F3B | xglx | xgkx | xglx | xglx | xgkx | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 悋 | U+608B | nykg | ktuf | nykg | nykg | nykg | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 悤 | U+60A4 | tlqn | tltn | tlqn | tlqn | tltn | tlqn | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 戼 | U+623C | angn | nagn | angn | angn | nagn | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 斉 | U+6589 | yjf | yjf | yjf、yjff | yjf、yjff | yjf | yjff | CNMan第三列；Rime已有候选时要求编码一致 |
| 斎 | U+658E | yjfi | yfij | yjfi、yjiu | yjfi、yjiu | yfij | yjfi | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 斲 | U+65B2 | anjr | anfr | anjr、nngr | anjr、nngr | anfr | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 昋 | U+660B | tdjf | gdjf | tdjf | tdjf | gdjf | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 栞 | U+681E | gdfs | ftfs | gdfs | gdfs | ftfs | gdfs | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 権 | U+6A29 | srwy | stdy | srwy | srwy | stdy | srwy | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 檇 | U+6A87 | swyn | swym | swyn | swyn | swym | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 歓 | U+6B53 | rwyw | tdhw | rwyw | rwyw | tdhw | rwyw | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 済 | U+6E08 | iyjg | iyjg | iyjf、iyjg | iyjf、iyjg | iyjg | iyjf | CNMan第三列；Rime已有候选时要求编码一致 |
| 潀 | U+6F40 | ilwu | ilwu | ilwu、ilww、ilwy | ilwu、ilww、ilwy | ilwu | ilwy | CNMan第三列；Rime已有候选时要求编码一致 |
| 潅 | U+6F45 | irwy | itdy | irwy | irwy | itdy | irwy | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 烒 | U+70D2 | oaag | eeee | oaag | oaag | oaag | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 獿 | U+737F | qtdt | qtgt | qtdt | qtdt | qtgt | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 盁 | U+76C1 | elf | pyfg | elf | elf | elf | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 瞗 | U+7797 | htvo | hwvo | htvo | htvo | hwvo | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 秥 | U+79E5 | thkg | ipbf | thkg | thkg | thkg | thkg | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 紎 | U+7D0E | xdy | thd | xdy | xdy | xdy | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 緖 | U+7DD6 | xftj | xfty | xftj | xftj | xfty | xftj | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 翴 | U+7FF4 | nlpy | glfl | nlpy | nlpy | nlpy | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 胐 | U+80D0 | ebmh | ebmh | ebmh、mubm | ebmh、mubm | ebmh | mubm | CNMan第三列；Rime已有候选时要求编码一致 |
| 脧 | U+8127 | ecwt | ecwt | ecwt、muct | ecwt、muct | ecwt | muct | CNMan第三列；Rime已有候选时要求编码一致 |
| 蚗 | U+8697 | jnwy | ggll | jnwy | jnwy | jnwy | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 裦 | U+88E6 | yqge | ywfe | yqge | yqge | ywfe | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 褎 | U+890E | yqge | ywfe | yqge | yqge | ywfe | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 褏 | U+890F | yqge | ywfe | yqge | yqge | ywfe | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 襃 | U+8943 | yqge | ywfe | yqge | yqge | ywfe | yqge | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 観 | U+89B3 | rwyq | tdhq | rwyq | rwyq | tdhq | rwyq | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 觰 | U+89F0 | qmfj | qefj | qmfj | qmfj | qefj | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 鄓 | U+9113 | thdb | ahnl | thdb | thdb | thdb | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 饂 | U+9942 | wpjl | wpjl | wpjl、wyvl | wpjl、wyvl | wpjl | wyvl | CNMan第三列；Rime已有候选时要求编码一致 |
| 魕 | U+9B55 | rqct | rqcw | rqct | rqct | rqcw | — | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 鼇 | U+9F07 | gqtx | gqtx | gqtv、gqtx | gqtv、gqtx | gqtx | gqtv | CNMan第三列；Rime已有候选时要求编码一致 |
| 龶 | U+9FB6 | gggg | gghg | gggg | — | gghg | gggg | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 龹 | U+9FB9 | udi | ufw | udi | — | ufw | udi | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 龺 | U+9FBA | fjj | fjh | fjj | — | fjj | fjj | CNMan不一致，取Rime最长登记码；极点同码另作交叉记录 |
| 鿪 | U+9FEA | ueyo | weyo | — | — | ueyo | — | CNMan与扩充表字形取码不一致，暂取wubi86-super；尚无独立全码佐证 |
| 鿰 | U+9FF0 | ifjh | — | — | — | ifjh | — | CNMan空码，取wubi86-super登记码 |
| 鿱 | U+9FF1 | gcn | — | — | — | gcn | — | CNMan空码，取wubi86-super登记码 |
| 鿲 | U+9FF2 | gkul | — | — | — | gkul | — | CNMan空码，取wubi86-super登记码 |
| 鿴 | U+9FF4 | qgtu | — | — | — | qgtu | — | CNMan空码，取wubi86-super登记码 |
| 鿵 | U+9FF5 | qgfn | — | — | — | qgfn | — | CNMan空码，取wubi86-super登记码 |
| 鿶 | U+9FF6 | qgye | — | — | — | qgye | — | CNMan空码，取wubi86-super登记码 |
| 鿷 | U+9FF7 | qguj | — | — | — | qguj | — | CNMan空码，取wubi86-super登记码 |
| 鿸 | U+9FF8 | qgtx | — | — | — | qgtx | — | CNMan空码，取wubi86-super登记码 |
| 鿹 | U+9FF9 | qgpm | — | — | — | qgpm | — | CNMan空码，取wubi86-super登记码 |
| 鿺 | U+9FFA | gtqg | — | — | — | gtqg | — | CNMan空码，取wubi86-super登记码 |
| 鿻 | U+9FFB | vnuh | — | — | — | vnuh | — | CNMan空码，取wubi86-super登记码 |
| 鿼 | U+9FFC | vnuk | — | — | — | vnuk | — | CNMan空码，取wubi86-super登记码 |
| 鿽 | U+9FFD | kpwf | — | — | — | kpwf | — | CNMan空码，取wubi86-super登记码 |
| 鿾 | U+9FFE | fyvb | — | — | — | fyvb | — | CNMan空码，取wubi86-super登记码 |
| 鿿 | U+9FFF | gehi | — | — | — | gehi | — | CNMan空码，取wubi86-super登记码 |

## 额外字典核对与限制

字典确认：

- [佀 WHNN](https://www.guoxuedashi.com/zidian/jg_321p.html)、[夒 DHHT](https://www.hanyuguoxue.com/zidian/zi-22802)、[夓 VDHT](https://www.cidianwang.com/zd/xia/xia30240.htm)。
- [弻 XGLX](https://www.cidianwang.com/wubi/u5f3b.htm)、[悤 TLQN](https://www.glbd.net/a/zidian/zi-24740)。
- [龶 GGGG](https://zdic.net/hans/龶)、[龺 FJJ](https://zdic.net/hans/龺)。

较新字符的独立字典往往未提供五笔码，部分抓取也受站点限流，未据此宣称逐字独立字典核验完成。以下字符的采用码在本次资料中只有一份公开码表直接支持：

鿪 `ueyo`、鿰 `ifjh`、鿱 `gcn`、鿲 `gkul`、鿴 `qgtu`、鿵 `qgfn`、鿶 `qgye`、鿷 `qguj`、鿸 `qgtx`、鿹 `qgpm`、鿺 `gtqg`、鿻 `vnuh`、鿼 `vnuk`、鿽 `kpwf`、鿾 `fyvb`、鿿 `gehi`。

特别是 `鿪` 存在字形和来源差异（CNMan `weyo`、扩充表 `ueyo`），本轮取扩充表登记码 `ueyo`，尚无独立全码佐证。[相关字形差异讨论](https://forum.freemdict.com/t/topic/26847)。这些是有来源的采用值，不是已确认的官方标准码。若要所有条目都达到独立字根核验标准，这些条目仍需后续复核。

## 数据快照

以下SHA256用于固定本次筛选和交叉比较的输入；下载内容不复制入运行时词库。

| 输入 | SHA256 |
| --- | --- |
| taosu-unicode18-Unihan_Variants.txt | `4ccfd34b08ac7b9c14353f6668ba43e3796d85c4cdce7952b635be16015aafa2` |
| taosu-unicode18-Blocks.txt | `a58f8d322f3c5e254f9f97b1cbf76a454a7e02de6ac35619a5e4f27aaabfd553` |
| taosu-cnman-CJK.txt | `ca03f8df43b95c5bfe5875a15da87564bac3b77c88729eeec819c159292ab7a5` |
| taosu-rime-wubi86.dict.yaml | `f833d86b72341fe82e069a425b6625f29ef85f1bc0f34f6fb7975fe514888b5a` |
| wubi86_jidian.txt | `3caf632d58e5ab354feefa86898010ea0f7d71aa44681d27fc9338c6664e103b` |
| taosu-wubi86-super.dict.yaml | `fc946267fa498d2fd89529cc5556f2476aa67da3388bd98dcde39d1f60c589d6` |
| taosu-microsoft-wubi86.tsv | `0557bfcb2e18699d2ebab2234ef90491734d7cfb064f09fb8ef1331ea17e8fb7` |
| wubi86_level_1.txt | `b927cf5bbe406115958e4253f9a31cc291033804583d56c4608990b78d62943f` |
| wubi86_level_2.txt | `1d31351b567635dcf7fb2addaf015d1365129c3752247915eae32e124e18964d` |
| wubi86_level_3.txt | `5e4815b636750943299c851014bbb158c543e4027facaaaeb77d3005369fcf28` |
| wubi86_level_4.txt | `6863fa6bb4b26b750535970b9821ebcd3c3bbb0768e8138ef141b4fbe1ee5278` |
| wubi86_8105_supplement.txt | `806efd8140a18b486b67b581a7fb1c5768ca5c4d192efc192ac371f58dd08b48` |

排除集合按码位排序后的UTF-8串SHA256：`328aa87fb03bef93b453b33bd430b4c45ca1854689304530ec12131a9607b5cd`。

已静态校验范围、去重、已有字不重复、简繁排除规则、全码格式、排序和覆盖计数；未编译、未运行输入法。
