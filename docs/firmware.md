# Firmware setup for PXE

The proxy cannot change firmware boot order. A typical desktop board has to try UEFI PXE first, boot the next device when Ironic offers no boot file, and start on its own when the smart plug restores mains.

1. Enter firmware setup at power on. The key is often Delete or F2. Load the firmware defaults, then apply the settings below.
2. Set the boot mode to UEFI. Disable CSM (Compatibility Support Module).
3. Disable Secure Boot. The Ironic IPA image and the usual iPXE builds are not signed for a consumer platform key, and Secure Boot rejects them.
4. Enable the UEFI network stack.
5. Enable IPv4 PXE on the NIC cabled to the provisioning network. Disable IPv6 PXE so the firmware does not wait on a second stack.
6. Disable Fast Boot and Ultra Fast Boot. Fast Boot skips device initialisation and often skips PXE.
7. Set **Restore on AC Power Loss** to **Power On**. The same item is labelled **AC Power Recovery** or **After Power Loss** on some boards. The smart plug removes mains. When the plug restores mains the board has to start without the case button. **Power Off** and **Last State** leave the machine dark after Ironic sends `On`.
8. Disable ErP or EuP if the board has it. ErP cuts standby power and ignores AC restore.
9. Set the boot order to the provisioning NIC, then the target disk. Enable the option that boots the next device when the current one fails, where the firmware has that option. Ironic serves a boot file while it is provisioning. A PXE timeout then falls through to the disk, which is how the installed operating system boots with a static boot order.
10. Set the disk mode to AHCI when the board offers Intel RST or RAID. Disks hidden behind RST are invisible to the Ironic ramdisk.
11. Save and exit. The first start after a mains cycle should reach the PXE prompt, then the disk when no boot file is offered.

Ironic still sends a one-shot PXE override before inspect and deploy. The proxy stores that PATCH and returns it on GET, which lets the conductor continue. The firmware keeps the order from this section. A `Once` override is cleared in memory when `PowerState` reaches `On`. See [power behaviour](power.md).
