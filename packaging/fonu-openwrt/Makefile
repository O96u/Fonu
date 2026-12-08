include $(TOPDIR)/rules.mk

PKG_NAME:=fonu
# Replaced by scripts/build-sdk.sh when staging a release payload.
PKG_VERSION:=0.0.0
PKG_RELEASE:=1
PKG_LICENSE:=GPL-3.0-only
PKG_MAINTAINER:=Fonu contributors
PKG_BUILD_DIR:=$(BUILD_DIR)/$(PKG_NAME)-$(PKG_VERSION)

include $(INCLUDE_DIR)/package.mk

define Package/fonu
  SECTION:=net
  CATEGORY:=Network
  TITLE:=Fonu reverse proxy and service management
  URL:=https://github.com/O96u/Fonu
  DEPENDS:=+ca-bundle +luci-base +rpcd +jshn
endef

define Package/fonu/description
  Go native reverse proxy, DDNS, ACME certificates, WAF and FRP.
  Includes the existing Fonu web administration interface.
endef

define Package/fonu/conffiles
/etc/config/fonu
endef

# This package deliberately consumes verified, architecture-matched release
# binaries. Go, Node and pnpm run on the build host, never on the router.
define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)
endef

define Build/Configure
endef

define Build/Compile
endef

define Package/fonu/install
	$(INSTALL_DIR) $(1)/usr/bin $(1)/usr/lib/fonu $(1)/usr/share/fonu/migrations $(1)/usr/share/fonu/licenses
	$(INSTALL_BIN) ./payload/fonu $(1)/usr/bin/fonu
	$(INSTALL_BIN) ./payload/frpc $(1)/usr/lib/fonu/frpc
	$(INSTALL_DATA) ./payload/migrations/*.sql $(1)/usr/share/fonu/migrations/
	$(INSTALL_DATA) ./payload/LICENSE $(1)/usr/share/fonu/licenses/Fonu.txt
	$(INSTALL_DATA) ./payload/FRP-LICENSE $(1)/usr/share/fonu/licenses/FRP.txt
	$(INSTALL_DIR) $(1)/etc/init.d $(1)/etc/config
	$(INSTALL_BIN) ./files/fonu.init $(1)/etc/init.d/fonu
	$(INSTALL_CONF) ./files/fonu.config $(1)/etc/config/fonu
	$(CP) ./files/luci/. $(1)/
	chmod 755 $(1)/usr/libexec/rpcd/luci.fonu
endef

define Package/fonu/postinst
#!/bin/sh
[ -n "${IPKG_INSTROOT}" ] && exit 0
rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*
[ ! -x /etc/init.d/rpcd ] || /etc/init.d/rpcd reload >/dev/null 2>&1 || true
exit 0
endef

$(eval $(call BuildPackage,fonu))
