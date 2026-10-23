# Console 前端

页面规范见 `frontend-guidelines.md`。

## 认证

浏览器通过 `/api` 访问 console 后端，代理需移除此前缀。登录分为邮箱密码与按需二次验证两步。恢复码通过验证器不可用入口使用。密码正确且启用两步验证时，未提供验证码的登录请求返回 HTTP 428、`second_factor_required`，不创建会话，也不增加失败次数。

Access token 保存在内存，refresh token 保存在 localStorage，页面刷新后通过 refresh 接口恢复会话。

`GET /v1/console/me` 返回 `totpEnabled`，账户页提供扫码绑定、手动添加及恢复码管理。显示名称通过 `PATCH /v1/console/me` 修改。
