package com.xtreeroot.mb.torrent

import java.net.URI
import java.net.URLDecoder

/** 仅允许资源详情页使用 HTTPS 或带有效哈希的标准磁力链接。 */
internal fun resourceLink(text: String): String? = runCatching {
    val uri = URI(text)
    if (uri.scheme == "https" && uri.host != null && uri.userInfo == null) return text
    if (!uri.scheme.equals("magnet", true)) return null
    val valid = uri.rawSchemeSpecificPart.substringAfter('?', "").split('&').any { item ->
        val pair = item.split('=', limit = 2)
        pair.size == 2 && pair[0] == "xt" && URLDecoder.decode(pair[1], "UTF-8").matches(
            Regex("urn:btih:([0-9a-fA-F]{40}|[A-Za-z2-7]{32})|urn:btmh:1220[0-9a-fA-F]{64}"))
    }
    text.takeIf { valid }
}.getOrNull()
