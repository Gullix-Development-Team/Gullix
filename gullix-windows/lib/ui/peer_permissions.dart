part of 'app.dart';

extension _PeerPermissions on _GullixShellState {
  bool _isLighthousePeer(String key) =>
      (c.snapshot.trusted[key] ?? '').startsWith('@lighthouse:') ||
      c.snapshot.lighthouses.any((site) => site.publicKey == key) ||
      c.gateway.customLighthouse?.publicKey == key;

  Widget peerPermissionButton(String key, String name) => IconButton(
    tooltip: c.tr('设备权限', 'Device permissions'),
    onPressed: c.connected && !c.busy
        ? () => managePeerPermissions(key, name)
        : null,
    icon: const Icon(Icons.admin_panel_settings_outlined, size: 19),
  );

  Future<void> managePeerPermissions(String key, String name) async {
    var permissions = c.gateway.peerPermissions(key);
    var saving = false;
    String? saveError;
    await showDialog<void>(
      context: context,
      builder: (dialog) => StatefulBuilder(
        builder: (context, update) {
          Future<void> save(bool allowed) async {
            if (saving) return;
            update(() {
              saving = true;
              saveError = null;
            });
            final failure = await c.run(
              () => c.gateway.setPeerPermission(
                key,
                tunPeerPermission,
                remove: !allowed,
              ),
              success: allowed
                  ? c.tr('已允许 TUN 组网', 'TUN networking allowed')
                  : c.tr('已撤销 TUN 组网权限', 'TUN networking permission revoked'),
            );
            if (!context.mounted) return;
            update(() {
              saving = false;
              saveError = failure;
              if (failure == null) permissions = c.gateway.peerPermissions(key);
            });
          }

          return AlertDialog(
            scrollable: true,
            title: Text(c.tr('设备权限', 'Device permissions')),
            content: SizedBox(
              width: 480,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    name.isEmpty ? shortKey(key) : '$name · ${shortKey(key)}',
                  ),
                  const SizedBox(height: 12),
                  FutureBuilder<List<PeerPermission>>(
                    future: permissions,
                    builder: (context, snapshot) {
                      if (snapshot.connectionState != ConnectionState.done) {
                        return const LinearProgressIndicator();
                      }
                      if (snapshot.hasError) {
                        return Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(c.localizedError(snapshot.error!)),
                            TextButton(
                              onPressed: () => update(() {
                                saveError = null;
                                permissions = c.gateway.peerPermissions(key);
                              }),
                              child: Text(c.tr('重试', 'Retry')),
                            ),
                          ],
                        );
                      }
                      return SwitchListTile(
                        contentPadding: EdgeInsets.zero,
                        title: Text(c.tr('允许 TUN 组网', 'Allow TUN networking')),
                        subtitle: Text(
                          c.tr(
                            '默认允许此设备组网。实际组网仍需在两端开启 TUN。',
                            'This device is allowed by default. Enable TUN on both devices to link them.',
                          ),
                        ),
                        value: snapshot.requireData.contains(tunPeerPermission),
                        onChanged: saving ? null : save,
                      );
                    },
                  ),
                  if (saving) const LinearProgressIndicator(),
                  if (saveError case final error?)
                    Text(
                      error,
                      style: TextStyle(
                        color: Theme.of(context).colorScheme.error,
                      ),
                    ),
                ],
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(dialog),
                child: Text(c.tr('关闭', 'Close')),
              ),
            ],
          );
        },
      ),
    );
  }
}
