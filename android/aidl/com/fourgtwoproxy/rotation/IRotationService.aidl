package com.fourgtwoproxy.rotation;

// Fixed operations only. No remote command strings or caller-supplied arguments.
interface IRotationService {
    String rotate() = 0;
    String status() = 1;
    void destroy() = 16777114;
}
