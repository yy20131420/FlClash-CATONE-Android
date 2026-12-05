import 'dart:async';

import 'package:fl_clash/common/common.dart';
import 'package:fl_clash/enum/enum.dart';
import 'package:fl_clash/providers/providers.dart';
import 'package:fl_clash/state.dart';
import 'package:fl_clash/ui/icons/icons.dart';
import 'package:fl_clash/widgets/widgets.dart';
import 'package:flutter/foundation.dart' show LicenseRegistry, kDebugMode;
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

String _localeText(
  BuildContext context, {
  required String zh,
  required String en,
}) => Localizations.localeOf(context).languageCode == 'zh' ? zh : en;

@immutable
class Contributor {
  final String avatar;
  final String name;

  const Contributor({required this.avatar, required this.name});
}

class AboutView extends ConsumerWidget {
  const AboutView({super.key});

  static const _contributors = [
    Contributor(avatar: 'assets/images/avatar/june2.jpg', name: 'June2'),
    Contributor(avatar: 'assets/images/avatar/arue.jpg', name: 'Arue'),
  ];

  Future<void> _checkUpdate(BuildContext context, WidgetRef ref) async {
    if (ref.read(loadingProvider(LoadingTag.checkUpdate))) return;
    final commonAction = ref.read(commonActionProvider.notifier);
    final channel = ref.read(appSettingProvider).updateChannel;
    final result = await globalState.loadingRun(
      () async => (release: await request.checkForUpdate(channel)),
      title: context.appLocalizations.checkUpdate,
      tag: LoadingTag.checkUpdate,
    );
    if (result == null) return;
    unawaited(
      commonAction.checkUpdateResultHandle(data: result.release, isUser: true),
    );
  }

  Widget _buildLinkItem({
    required Glyph glyph,
    required String title,
    required String url,
    required String label,
  }) {
    return ListItem(
      leading: _GlyphBadge(glyph: glyph),
      title: Text(title),
      subtitle: Text(label, maxLines: 1, overflow: TextOverflow.ellipsis),
      trailing: const GlyphIcon(AppGlyphs.openExternal),
      onTap: () {
        dialogs.openUrl(url);
      },
    );
  }

  Future<void> _showOpenSourceInfo(BuildContext context) async {
    final packageInfo = globalState.packageInfo;
    final catoneVersion = packageInfo.version;
    final clientBuild = '${packageInfo.version}+${packageInfo.buildNumber}';
    const buildType = kDebugMode ? 'Debug' : 'Release';
    final message = _localeText(
      context,
      zh:
          '''客户端名称：FlClash CATONE
CATONE 版本：$catoneVersion
构建类型：$buildType
发布状态：非正式测试版（不是稳定版或正式发行版）
CATONE Protocol：独立 Go 客户端/服务端；协议版本：0.1-draft，尚未冻结或独立审计。
Android CATONE 路径已接入 GoMobile、Android VpnService/TUN 与 Keystore 加密配置导入。
本机/loopback TCP+UDP E2E 已通过；尚无真实服务器或设备连接验收。
普通 FlClash 配置继续使用 Mihomo；CATONE 配置导入与隧道目前仅支持 Android。
客户端构建版本：$clientBuild
Mihomo 内核版本：1.10.0；锁定源码提交：fea29264f541cba170bb8b7dda84697aa1dbcc3b。

CATONE Android 客户端仓库：https://github.com/yy20131420/FlClash-CATONE-Android
CATONE Protocol 协议仓库：https://github.com/yy20131420/CATONE-Protocol
项目所有者主页：https://github.com/yy20131420
基础项目：FlClash v0.9.5。原作者：chen08209；原项目：FlClash。
FlClash 原项目：https://github.com/chen08209/FlClash
原项目 Releases：https://github.com/chen08209/FlClash/releases
FlClash 原项目许可证：GPL-3.0。CATONE 自有代码在本衍生版本中同样按 GPL-3.0 提供；完整许可证和上游版权声明随包保留。第三方组件分别遵循各自许可证，可在本页查看运行时注册的文本。
版权联系：gcdwscn@gmail.com

「CATONE 是基于 FlClash 开源项目进行二次开发的独立项目，并非 FlClash 官方版本。FlClash 原项目的著作权及相关权利归原作者和相应权利人所有。本项目保留原项目的版权声明及许可证要求。」

本构建为测试用途，未在真机或真实服务器上验收连接。Mihomo 内核源码未修改。法律声明、免责声明和隐私政策见源码包 docs/legal/。''',
      en:
          '''Client name: FlClash CATONE
CATONE version: $catoneVersion
Build type: $buildType
Release status: Unofficial test build; not a stable or official release.
CATONE Protocol: independent Go client/server; version 0.1-draft, not frozen or independently audited.
The Android CATONE path is integrated with GoMobile, Android VpnService/TUN, and Keystore-encrypted profile import.
Local/loopback TCP+UDP E2E passed; no real-server or device connectivity has been validated.
Ordinary FlClash profiles still use Mihomo; CATONE import and tunneling are Android-only.
Client build: $clientBuild
Mihomo kernel: 1.10.0; pinned source commit: fea29264f541cba170bb8b7dda84697aa1dbcc3b.

CATONE Android client repository: https://github.com/yy20131420/FlClash-CATONE-Android
CATONE Protocol repository: https://github.com/yy20131420/CATONE-Protocol
Project owner: https://github.com/yy20131420
Base project: FlClash v0.9.5. Original author: chen08209; upstream project: FlClash.
FlClash source: https://github.com/chen08209/FlClash
Original releases: https://github.com/chen08209/FlClash/releases
FlClash upstream license: GPL-3.0. CATONE-authored code in this derivative is also provided under GPL-3.0; the complete license and upstream copyright notices are retained in the package. Third-party components retain their respective licenses; runtime-registered texts are available on this page.
Copyright contact: gcdwscn@gmail.com

“CATONE is an independent project derived from the open-source FlClash project and is not an official FlClash version. Copyright and related rights in the original FlClash project belong to its original author and respective rights holders. This project retains the original copyright notices and license obligations.”

This is an unofficial test build, not a stable or official release; connectivity has not been validated on a physical device or real server. Mihomo kernel source is unchanged. The legal notice, disclaimer, and privacy policy are in `docs/legal/` in the source package.''',
    );
    await dialogs.showAlert(
      title: _localeText(
        context,
        zh: 'CATONE 版本与开源致谢',
        en: 'CATONE version and open-source credits',
      ),
      message: TextSpan(text: message),
    );
  }

  Future<void> _showThirdPartyLicenses(BuildContext context) async {
    final sections = <String>[];
    await for (final entry in LicenseRegistry.licenses) {
      final packages = entry.packages.toList()..sort();
      if (packages.isEmpty) continue;
      final licenseText = entry.paragraphs.map((p) => p.text).join('\n\n');
      sections.add('${packages.join(', ')}\n\n$licenseText');
    }
    final message = sections.isEmpty
        ? _localeText(
            context,
            zh: '当前运行环境未注册可显示的第三方许可证文本。',
            en: 'No third-party license texts are registered in this runtime.',
          )
        : sections.join('\n\n────────────────────\n\n');
    await dialogs.showAlert(
      title: _localeText(
        context,
        zh: '第三方依赖许可证',
        en: 'Third-party dependency licenses',
      ),
      message: TextSpan(text: message),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final appLocalizations = context.appLocalizations;
    final isLoading = ref.watch(loadingProvider(LoadingTag.checkUpdate));
    final badgeRowHeight = _GlyphBadge.rowHeightOf(context);
    final catoneVersion = globalState.packageInfo.version;
    return Scaffold(
      isLoading: isLoading,
      title: appLocalizations.about,
      body: ListView(
        padding: context.listInsets.page().copyWith(
          top: context.contentTopPadding,
          bottom: 32 + context.bottomInset,
        ),
        children: [
          _AboutHero(
            isCheckingUpdate: isLoading,
            onCheckUpdate: () {
              _checkUpdate(context, ref);
            },
            onEnterDeveloperMode: () {
              ref
                  .read(appSettingProvider.notifier)
                  .update((state) => state.copyWith(developerMode: true));
              dialogs.showBanner(
                appLocalizations.developerModeEnableTip,
                level: BannerLevel.success,
              );
            },
          ),
          const SizedBox(height: 8),
          generateSection(
            title: appLocalizations.update,
            items: [
              ConfigToggleItem(
                leading: const _GlyphBadge(glyph: AppGlyphs.autoCheckUpdate),
                minHeight: badgeRowHeight,
                title: (l) => l.autoCheckUpdate,
                selector: appSettingProvider.select(
                  (state) => state.autoCheckUpdate,
                ),
                onChanged: (ref, value) => ref
                    .read(appSettingProvider.notifier)
                    .update((state) => state.copyWith(autoCheckUpdate: value)),
              ),
              ConfigOptionsItem<UpdateChannel>(
                leading: const _GlyphBadge(glyph: AppGlyphs.updateChannel),
                minHeight: badgeRowHeight,
                title: (l) => l.updateChannel,
                options: UpdateChannel.values,
                textBuilder: (channel) => channel.label,
                selector: appSettingProvider.select(
                  (state) => state.updateChannel,
                ),
                onChanged: (ref, value) => ref
                    .read(appSettingProvider.notifier)
                    .update((state) => state.copyWith(updateChannel: value)),
              ),
            ],
          ),
          generateSection(
            title: _localeText(
              context,
              zh: 'CATONE 项目资料',
              en: 'CATONE project information',
            ),
            items: [
              ListItem(
                leading: const _GlyphBadge(glyph: AppGlyphs.code),
                minTileHeight: badgeRowHeight,
                title: Text(
                  _localeText(
                    context,
                    zh: '版本、协议与开源致谢',
                    en: 'Version, protocol and open-source credits',
                  ),
                ),
                subtitle: Text(
                  _localeText(
                    context,
                    zh: 'FlClash CATONE v$catoneVersion · Protocol 0.1-draft · Android 已接入（未真机验收）· Mihomo 1.10.0',
                    en: 'FlClash CATONE v$catoneVersion · Protocol 0.1-draft · Android integrated (not device-validated) · Mihomo 1.10.0',
                  ),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
                trailing: const GlyphIcon(AppGlyphs.openExternal),
                onTap: () => _showOpenSourceInfo(context),
              ),
              ListItem(
                leading: const _GlyphBadge(glyph: AppGlyphs.code),
                minTileHeight: badgeRowHeight,
                title: Text(
                  _localeText(
                    context,
                    zh: '第三方依赖许可证',
                    en: 'Third-party dependency licenses',
                  ),
                ),
                subtitle: Text(
                  _localeText(
                    context,
                    zh: '查看随应用注册的许可证文本',
                    en: 'View license texts registered by this application',
                  ),
                ),
                trailing: const GlyphIcon(AppGlyphs.openExternal),
                onTap: () => _showThirdPartyLicenses(context),
              ),
            ],
          ),
          generateSection(
            title: appLocalizations.more,
            items: [
              _buildLinkItem(
                glyph: AppGlyphs.code,
                title: appLocalizations.project,
                url: 'https://github.com/yy20131420',
                label: 'github.com/yy20131420 · GitHub profile',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.code,
                title: _localeText(
                  context,
                  zh: 'FlClash CATONE Android 客户端仓库',
                  en: 'FlClash CATONE Android client repository',
                ),
                url: 'https://github.com/yy20131420/FlClash-CATONE-Android',
                label: 'github.com/yy20131420/FlClash-CATONE-Android',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.code,
                title: _localeText(
                  context,
                  zh: 'CATONE Protocol 协议仓库',
                  en: 'CATONE Protocol repository',
                ),
                url: 'https://github.com/yy20131420/CATONE-Protocol',
                label: 'github.com/yy20131420/CATONE-Protocol',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.code,
                title: _localeText(
                  context,
                  zh: 'FlClash 原项目',
                  en: 'FlClash upstream project',
                ),
                url: 'https://github.com/chen08209/FlClash',
                label: 'github.com/chen08209/FlClash',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.cpu,
                title: appLocalizations.core,
                url: 'https://github.com/chen08209/Clash.Meta/tree/FlClash',
                label: 'Mihomo 1.10.0 · pinned commit fea29264',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.code,
                title: _localeText(
                  context,
                  zh: 'FlClash 原项目 Releases',
                  en: 'FlClash upstream releases',
                ),
                url: 'https://github.com/chen08209/FlClash/releases',
                label: 'github.com/chen08209/FlClash/releases',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.send,
                title: 'Telegram',
                url: 'https://t.me/FlClash',
                label: 't.me/FlClash',
              ),
            ],
          ),
          generateSection(
            title: _localeText(
              context,
              zh: 'FlClash 原项目贡献者',
              en: 'FlClash upstream contributors',
            ),
            items: [
              for (final contributor in _contributors)
                ListItem(
                  leading: Container(
                    width: 40,
                    height: 40,
                    foregroundDecoration: BoxDecoration(
                      shape: BoxShape.circle,
                      image: DecorationImage(
                        image: AssetImage(contributor.avatar),
                        fit: BoxFit.cover,
                      ),
                    ),
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: context.colorScheme.primaryContainer,
                    ),
                  ),
                  title: Text(contributor.name),
                  subtitle: Text(appLocalizations.appIconDesign),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _AboutHero extends StatelessWidget {
  final bool isCheckingUpdate;
  final VoidCallback onCheckUpdate;
  final VoidCallback onEnterDeveloperMode;

  const _AboutHero({
    required this.isCheckingUpdate,
    required this.onCheckUpdate,
    required this.onEnterDeveloperMode,
  });

  static const _logoSize = 96.0;
  static const _logoInset = 14.0;

  @override
  Widget build(BuildContext context) {
    final colorScheme = context.colorScheme;
    final appLocalizations = context.appLocalizations;
    return Padding(
      padding: context.listInsets.page(top: infoSectionSpacing),
      child: Column(
        children: [
          _DeveloperModeDetector(
            onEnterDeveloperMode: onEnterDeveloperMode,
            child: DecoratedBox(
              decoration: ShapeDecoration(
                color: context.raisedSurfaceLevel.colorOf(colorScheme),
                shape: AppShape.all(AppCorner.fit(_logoSize)),
              ),
              child: Padding(
                padding: const EdgeInsets.all(_logoInset),
                child: Image.asset(
                  'assets/images/icon.png',
                  width: _logoSize - _logoInset * 2,
                  height: _logoSize - _logoInset * 2,
                ),
              ),
            ),
          ),
          const SizedBox(height: 20),
          Text(
            appDisplayName,
            style: AppTextStyle.title2.of(context, emphasized: true),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            alignment: WrapAlignment.center,
            children: [
              _Pill(
                label: _localeText(
                  context,
                  zh: 'FlClash CATONE 非正式测试版',
                  en: 'FlClash CATONE unofficial test build',
                ),
                color: colorScheme.primary,
                foregroundColor: colorScheme.onPrimary,
              ),
              _Pill(
                label: installedVersionLabel(globalState.packageInfo.version),
                color: context.raisedSurfaceLevel.colorOf(colorScheme),
                foregroundColor: colorScheme.onSurfaceVariant,
              ),
              _Pill(
                label: 'GPL-3.0',
                color: context.raisedSurfaceLevel.colorOf(colorScheme),
                foregroundColor: colorScheme.onSurfaceVariant,
              ),
            ],
          ),
          const SizedBox(height: 16),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: Text(
              _localeText(
                context,
                zh: 'FlClash CATONE 是基于 FlClash v0.9.5 的独立开源衍生客户端，并非 FlClash 官方版本或官方背书。协议仍为 0.1-draft；Android CATONE 路径尚无真机或真实服务器连接验收。普通 FlClash 配置仍走 Mihomo。',
                en: 'FlClash CATONE is an independent open-source derivative based on FlClash v0.9.5, not an official FlClash version or endorsed build. Protocol 0.1-draft and the Android CATONE path have not been validated on a physical device or real server. Ordinary FlClash profiles still use Mihomo.',
              ),
              textAlign: TextAlign.center,
              style: AppTextStyle.subheadline
                  .of(context)
                  .copyWith(color: colorScheme.onSurfaceVariant, height: 1.5),
            ),
          ),
          const SizedBox(height: 20),
          TonalButton(
            size: TonalButtonSize.bar,
            glyph: AppGlyphs.sync,
            label: appLocalizations.checkUpdate,
            onPressed: isCheckingUpdate ? null : onCheckUpdate,
          ),
        ],
      ),
    );
  }
}

class _Pill extends StatelessWidget {
  final String label;
  final Color color;
  final Color foregroundColor;

  const _Pill({
    required this.label,
    required this.color,
    required this.foregroundColor,
  });

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: ShapeDecoration(color: color, shape: AppShape.full),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
        child: Text(
          label,
          style: AppTextStyle.caption1
              .of(context, emphasized: true)
              .copyWith(color: foregroundColor),
        ),
      ),
    );
  }
}

class _GlyphBadge extends StatelessWidget {
  final Glyph glyph;

  const _GlyphBadge({required this.glyph});

  /// A row with a subtitle stands this tall around the badge, so a row
  /// without one takes the height too to keep the same margins.
  static double rowHeightOf(BuildContext context) =>
      MeasureScope.of(context).listTwoLineRowHeight(ListTextScope.of(context));

  @override
  Widget build(BuildContext context) {
    final colorScheme = context.colorScheme;
    return DecoratedBox(
      decoration: ShapeDecoration(
        color: context.raisedSurfaceLevel.colorOf(colorScheme),
        shape: AppShape.md,
      ),
      child: SizedBox.square(
        dimension: 40,
        child: Center(
          child: GlyphIcon(
            glyph,
            size: 20,
            color: colorScheme.onSurfaceVariant,
          ),
        ),
      ),
    );
  }
}

class _DeveloperModeDetector extends StatefulWidget {
  final Widget child;
  final VoidCallback onEnterDeveloperMode;

  const _DeveloperModeDetector({
    required this.child,
    required this.onEnterDeveloperMode,
  });

  @override
  State<_DeveloperModeDetector> createState() => _DeveloperModeDetectorState();
}

class _DeveloperModeDetectorState extends State<_DeveloperModeDetector> {
  int _counter = 0;
  Timer? _timer;

  void _handleTap() {
    _counter++;
    if (_counter >= 5) {
      widget.onEnterDeveloperMode();
      _resetCounter();
    } else {
      _timer?.cancel();
      _timer = Timer(const Duration(seconds: 1), _resetCounter);
    }
  }

  void _resetCounter() {
    _counter = 0;
    _timer?.cancel();
    _timer = null;
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(onTap: _handleTap, child: widget.child);
  }
}
