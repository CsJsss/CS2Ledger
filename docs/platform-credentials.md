# 平台凭据获取方法

本文档说明如何获取 CS2 Ledger 各平台所需的凭据。请妥善保管 Token、Cookie、API Key 与私钥，不要上传到第三方平台或分享给他人。

## 支持的平台

| 平台 | 标识 | 凭据类型 |
|------|------|----------|
| BUFF | `buff` | Cookie |
| 悠悠有品 | `youpin` | Token |
| C5 | `c5` | API Key |
| ECO | `eco` | Partner ID + RSA 私钥 |
| CSQAQ | `csqaq` | API Token |

## BUFF — 网页 Cookie

1. 打开浏览器并登录 [buff.163.com](https://buff.163.com)
2. 按 `F12` 打开开发者工具，切换到 **Network（网络）** 标签
3. 刷新页面，点击任意发往 `buff.163.com` 的请求
4. 在 **Request Headers** 中找到 `Cookie` 字段，复制完整的 Cookie 字符串

> **注意：** Cookie 会过期。如果数据同步失败，大概率是 Cookie 失效，重新获取即可。

## 悠悠有品 — 网页 Token

1. 打开浏览器并登录 [youpin898.com](https://www.youpin898.com)
2. 按 `F12` 打开开发者工具，切换到 **Network（网络）** 标签
3. 刷新页面，点击任意发往 `api.youpin898.com` 的请求
4. 在 **Request Headers** 中找到 `Authorization` 字段，复制 `Bearer` 后面的 Token 字符串

## C5 — Open API Key

1. 登录 [C5 开放平台](https://www.c5game.com/open)
2. 进入 **申请开通 → 前往API管理** [页面](https://www.c5game.com/user/user/open-api)
3. 复制 **app-key**（即 API Key）

## ECO — Partner ID + RSA 私钥

ECO 使用开放平台 API，凭据格式为 `PartnerId:私钥PEM`。

1. 手机登录 ECO, 在**我的 -> 开放平台**中, 申请入驻
2. 生成RSA公钥私钥: 请妥善保管RSA私钥
   ```bash
    openssl genrsa -out private_key.pem 2048
    openssl rsa -in private_key.pem -pubout -out public_key.pem
   ```
3. 在ECO 开放平台设置中, 开启签名验证, 并上传RSA公钥
4. 找到 **Partner ID** 和 **RSA 私钥**（通常为 PEM 格式），添加到ECO账号

> 私钥中的换行可以用 `\n` 表示，直接写在一行或多行粘贴均可。

## CSQAQ — API Token

1. 前往 [csqaq.com](https://www.csqaq.com) 注册账号
2. 在个人中心获取 API Token
3. 在 CS2Ledger 中添加 csqaq 账户，输入 Token 即可
